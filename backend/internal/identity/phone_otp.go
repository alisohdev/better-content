package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bettercontent/backend/internal/transport"
	"bettercontent/backend/internal/workspace"
	"github.com/google/uuid"
)

const (
	otpTTL         = 3 * time.Minute
	otpMaxAttempts = 5
	otpCooldown    = 60 * time.Second
	otpDailyWindow = 24 * time.Hour
	otpDailyLimit  = 10
)

type SMSSender interface {
	SendOTP(ctx context.Context, phone, code string) error
}

type MemorySMS struct {
	codes map[string]string
	err   error
}

func (m *MemorySMS) SendOTP(_ context.Context, phone, code string) error {
	if m.err != nil {
		return m.err
	}
	if m.codes == nil {
		m.codes = map[string]string{}
	}
	m.codes[phone] = code
	return nil
}

func (m *MemorySMS) Code(phone string) string {
	if m == nil || m.codes == nil {
		return ""
	}
	return m.codes[phone]
}

type FileSMS struct {
	Dir string
}

func (s FileSMS) SendOTP(_ context.Context, phone, code string) error {
	directory := s.Dir
	if directory == "" {
		directory = filepath.Join(".data", "mock-sms")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	path := filepath.Join(directory, mockSMSFileName(phone))
	return os.WriteFile(path, []byte(code), 0o600)
}

func mockSMSFileName(phone string) string {
	return strings.TrimPrefix(phone, "+")
}

func (s *Service) UseSMS(sender SMSSender) {
	s.sms = sender
}

func (s *Service) StartPhoneOtp(w http.ResponseWriter, r *http.Request) {
	if !s.allowRequest(w, r) {
		return
	}
	var request transport.StartPhoneOtpRequest
	if err := transport.DecodeJSON(r, &request); err != nil {
		transport.HandleDecodeError(w, err)
		return
	}
	phone, err := NormalizePhone(request.Phone)
	if err != nil {
		transport.WriteError(w, http.StatusBadRequest, transport.VALIDATIONERROR, map[string]string{"phone": "INVALID_PHONE"})
		return
	}
	if s.production {
		transport.WriteError(w, http.StatusServiceUnavailable, transport.SERVICEUNAVAILABLE, nil)
		return
	}
	now := s.clock.Now().UTC()
	tx, err := s.database.BeginTx(r.Context(), nil)
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	defer tx.Rollback()
	var latest sql.NullTime
	var count int
	if err := tx.QueryRowContext(r.Context(), `
		SELECT MAX(created_at), COUNT(*)
		FROM otp_challenges
		WHERE phone = $1 AND created_at > $2
	`, phone, now.Add(-otpDailyWindow)).Scan(&latest, &count); err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	if count >= otpDailyLimit || (latest.Valid && now.Sub(latest.Time) < otpCooldown) {
		transport.WriteError(w, http.StatusTooManyRequests, transport.RATELIMITED, nil)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE otp_challenges SET consumed = true WHERE phone = $1 AND consumed = false`, phone); err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	challengeID, err := newSessionToken()
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	code, err := randomOTPCode()
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	verifier := s.otpDigest(challengeID + ":" + code)
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO otp_challenges (id, phone, verifier, expires_at, created_at, attempts, consumed)
		VALUES ($1, $2, $3, $4, $5, 0, false)
	`, challengeID, phone, verifier, now.Add(otpTTL), now); err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	if err := tx.Commit(); err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	sender := s.sms
	if sender == nil {
		sender = FileSMS{}
	}
	if err := sender.SendOTP(r.Context(), phone, code); err != nil {
		_, _ = s.database.ExecContext(r.Context(), `UPDATE otp_challenges SET consumed = true WHERE id = $1`, challengeID)
	}
	writeJSON(w, http.StatusOK, transport.StartPhoneOtpResponse{ChallengeId: challengeID})
}

func (s *Service) VerifyPhoneOtp(w http.ResponseWriter, r *http.Request) {
	if !s.allowRequest(w, r) {
		return
	}
	var request transport.VerifyPhoneOtpRequest
	if err := transport.DecodeJSON(r, &request); err != nil {
		transport.HandleDecodeError(w, err)
		return
	}
	code := NormalizeDigits(strings.TrimSpace(request.Code))
	if len(code) != 6 || !digitsOnly(code) || request.ChallengeId == "" {
		transport.WriteError(w, http.StatusUnauthorized, transport.UNAUTHORIZED, nil)
		return
	}
	now := s.clock.Now().UTC()
	tx, err := s.database.BeginTx(r.Context(), nil)
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	defer tx.Rollback()
	var phone, verifier string
	err = tx.QueryRowContext(r.Context(), `
		UPDATE otp_challenges
		SET attempts = attempts + 1
		WHERE id = $1 AND consumed = false AND attempts < $2 AND expires_at > $3
		RETURNING phone, verifier
	`, request.ChallengeId, otpMaxAttempts, now).Scan(&phone, &verifier)
	if errors.Is(err, sql.ErrNoRows) {
		transport.WriteError(w, http.StatusUnauthorized, transport.UNAUTHORIZED, nil)
		return
	}
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	if !hmac.Equal([]byte(verifier), []byte(s.otpDigest(request.ChallengeId+":"+code))) {
		if err := tx.Commit(); err != nil {
			transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
			return
		}
		transport.WriteError(w, http.StatusUnauthorized, transport.UNAUTHORIZED, nil)
		return
	}
	user, err := ensurePhoneUser(r.Context(), tx, phone, now)
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	if _, err := workspace.GetOrCreateDefaultWorkspace(r.Context(), tx, user.ID); err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	sessionToken, err := newSessionToken()
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	session, err := createSession(r.Context(), tx, user.ID, sessionToken, requestMetadata(r), now)
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `UPDATE otp_challenges SET consumed = true WHERE id = $1`, request.ChallengeId); err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	if err := tx.Commit(); err != nil {
		transport.WriteError(w, http.StatusInternalServerError, transport.INTERNALERROR, nil)
		return
	}
	s.setSessionCookie(w, session.Token, session.ExpiresAt)
	writeJSON(w, http.StatusOK, sessionResponse(session.User, session.ExpiresAt))
}

func (s *Service) refusePasswordAuth(w http.ResponseWriter, r *http.Request) {
	if !s.allowRequest(w, r) {
		return
	}
	transport.WriteError(w, http.StatusUnauthorized, transport.UNAUTHORIZED, nil)
}

func ensurePhoneUser(ctx context.Context, tx *sql.Tx, phone string, now time.Time) (authUser, error) {
	user := authUser{ID: uuid.NewString(), Name: phone, Email: phoneEmail(phone), Phone: phone}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO "user" (id, name, email, email_verified, phone, created_at, updated_at)
		VALUES ($1, $2, $3, true, $4, $5, $5)
		ON CONFLICT (phone) DO NOTHING
	`, user.ID, user.Name, user.Email, phone, now)
	if err != nil {
		return authUser{}, err
	}
	var stored authUser
	err = tx.QueryRowContext(ctx, `SELECT id, name, email, phone FROM "user" WHERE phone = $1`, phone).Scan(&stored.ID, &stored.Name, &stored.Email, &stored.Phone)
	return stored, err
}

func phoneEmail(phone string) string {
	return fmt.Sprintf("%s@phone.better-content.invalid", strings.TrimPrefix(phone, "+"))
}

func (s *Service) otpDigest(value string) string {
	mac := hmac.New(sha256.New, []byte(s.otpSecret))
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func randomOTPCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func NormalizeDigits(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return r - '۰' + '0'
		case r >= '٠' && r <= '٩':
			return r - '٠' + '0'
		default:
			return r
		}
	}, value)
}

func NormalizePhone(value string) (string, error) {
	phone := NormalizeDigits(strings.TrimSpace(value))
	phone = strings.ReplaceAll(phone, " ", "")
	phone = strings.ReplaceAll(phone, "-", "")
	switch {
	case strings.HasPrefix(phone, "0"):
		phone = "+98" + phone[1:]
	case strings.HasPrefix(phone, "98"):
		phone = "+" + phone
	}
	if len(phone) != 13 || !strings.HasPrefix(phone, "+989") {
		return "", errors.New("invalid phone")
	}
	if !digitsOnly(phone[1:]) {
		return "", errors.New("invalid phone")
	}
	return phone, nil
}

func digitsOnly(value string) bool {
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return value != ""
}
