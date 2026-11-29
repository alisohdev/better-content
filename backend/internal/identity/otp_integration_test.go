package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bettercontent/backend/internal/transport"
)

func TestPhoneOTPLoginSessionAndRejections(t *testing.T) {
	database := openIdentityTestDatabase(t)
	now := time.Date(2026, time.November, 26, 9, 0, 0, 0, time.UTC)
	clock := &movingClock{now: now}
	sms := &MemorySMS{}
	service := NewService(database, "http://localhost:3000", strings.Repeat("s", 32), clock, false)
	service.UseSMS(sms)
	phone := "+989123456789"
	t.Cleanup(func() {
		_, _ = database.ExecContext(context.Background(), `DELETE FROM otp_challenges WHERE phone = $1`, phone)
		_, _ = database.ExecContext(context.Background(), `DELETE FROM "user" WHERE phone = $1`, phone)
	})

	started := sendAuthRequest(t, service.StartPhoneOtp, http.MethodPost, "/api/v1/auth/otp/start", "http://localhost:3000", transport.StartPhoneOtpRequest{Phone: "۰۹۱۲۳۴۵۶۷۸۹"})
	if started.Code != http.StatusOK || strings.Contains(started.Body.String(), sms.Code(phone)) || strings.Contains(started.Body.String(), `"code"`) {
		t.Fatalf("start response = %d %s", started.Code, started.Body.String())
	}
	var challenge transport.StartPhoneOtpResponse
	if err := json.Unmarshal(started.Body.Bytes(), &challenge); err != nil || challenge.ChallengeId == "" {
		t.Fatalf("decode start: %v body=%s", err, started.Body.String())
	}
	var storedVerifier string
	if err := database.QueryRowContext(context.Background(), `SELECT verifier FROM otp_challenges WHERE id = $1`, challenge.ChallengeId).Scan(&storedVerifier); err != nil {
		t.Fatalf("read verifier: %v", err)
	}
	if storedVerifier == sms.Code(phone) || storedVerifier != service.otpDigest(challenge.ChallengeId+":"+sms.Code(phone)) {
		t.Fatal("stored verifier is not the challenge-bound HMAC")
	}

	wrong := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: challenge.ChallengeId, Code: "000000"})
	if wrong.Code != http.StatusUnauthorized || len(wrong.Result().Cookies()) != 0 {
		t.Fatalf("wrong code = %d cookies=%d", wrong.Code, len(wrong.Result().Cookies()))
	}

	verified := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: challenge.ChallengeId, Code: sms.Code(phone)})
	if verified.Code != http.StatusOK || len(verified.Result().Cookies()) != 1 {
		t.Fatalf("verify = %d %s", verified.Code, verified.Body.String())
	}
	var first transport.SessionResponse
	if err := json.Unmarshal(verified.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if first.User.Phone != phone {
		t.Fatalf("session phone = %s", first.User.Phone)
	}
	sessionRequest := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	sessionRequest.AddCookie(verified.Result().Cookies()[0])
	sessionResponseRecorder := httptest.NewRecorder()
	service.GetSession(sessionResponseRecorder, sessionRequest)
	if sessionResponseRecorder.Code != http.StatusOK || !strings.Contains(sessionResponseRecorder.Body.String(), phone) {
		t.Fatalf("session read = %d %s", sessionResponseRecorder.Code, sessionResponseRecorder.Body.String())
	}
	reused := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: challenge.ChallengeId, Code: sms.Code(phone)})
	if reused.Code != http.StatusUnauthorized || len(reused.Result().Cookies()) != 0 {
		t.Fatalf("reused code = %d", reused.Code)
	}

	var workspaces int
	if err := database.QueryRowContext(context.Background(), `SELECT count(*) FROM workspace_members WHERE user_id = $1 AND role = 'owner'`, first.User.Id).Scan(&workspaces); err != nil || workspaces != 1 {
		t.Fatalf("owner memberships = %d err=%v", workspaces, err)
	}

	signedOut := httptest.NewRecorder()
	signOutRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sign-out", nil)
	signOutRequest.Header.Set("Origin", "http://localhost:3000")
	signOutRequest.AddCookie(verified.Result().Cookies()[0])
	service.SignOut(signedOut, signOutRequest)
	if signedOut.Code != http.StatusOK || len(signedOut.Result().Cookies()) == 0 || signedOut.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatalf("sign-out = %d", signedOut.Code)
	}
	afterSignOut := httptest.NewRecorder()
	cleared := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	cleared.AddCookie(signedOut.Result().Cookies()[0])
	service.GetSession(afterSignOut, cleared)
	if strings.TrimSpace(afterSignOut.Body.String()) != "null" {
		t.Fatalf("session after sign-out = %s", afterSignOut.Body.String())
	}

	clock.now = clock.now.Add(otpCooldown + time.Second)
	secondStart := sendAuthRequest(t, service.StartPhoneOtp, http.MethodPost, "/api/v1/auth/otp/start", "http://localhost:3000", transport.StartPhoneOtpRequest{Phone: phone})
	if secondStart.Code != http.StatusOK {
		t.Fatalf("second start = %d %s", secondStart.Code, secondStart.Body.String())
	}
	var second transport.StartPhoneOtpResponse
	if err := json.Unmarshal(secondStart.Body.Bytes(), &second); err != nil {
		t.Fatal(err)
	}
	secondVerify := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: second.ChallengeId, Code: sms.Code(phone)})
	var again transport.SessionResponse
	if secondVerify.Code != http.StatusOK || json.Unmarshal(secondVerify.Body.Bytes(), &again) != nil || again.User.Id != first.User.Id {
		t.Fatalf("second login = %d %s", secondVerify.Code, secondVerify.Body.String())
	}
	var users int
	if err := database.QueryRowContext(context.Background(), `SELECT count(*) FROM "user" WHERE phone = $1`, phone).Scan(&users); err != nil || users != 1 {
		t.Fatalf("users for phone = %d err=%v", users, err)
	}

	passwordLogin := sendAuthRequest(t, service.SignIn, http.MethodPost, "/api/v1/auth/sign-in", "http://localhost:3000", transport.SignInRequest{Email: "person@example.com", Password: "secure password 123"})
	if passwordLogin.Code != http.StatusUnauthorized || len(passwordLogin.Result().Cookies()) != 0 {
		t.Fatalf("password sign-in = %d cookies=%d", passwordLogin.Code, len(passwordLogin.Result().Cookies()))
	}
}

func TestPhoneOTPExpiryResendAttemptsAndLimits(t *testing.T) {
	database := openIdentityTestDatabase(t)
	clock := &movingClock{now: time.Date(2026, time.November, 26, 10, 0, 0, 0, time.UTC)}
	sms := &MemorySMS{}
	service := NewService(database, "http://localhost:3000", strings.Repeat("s", 32), clock, false)
	service.UseSMS(sms)
	phone := "+989123456780"
	t.Cleanup(func() {
		_, _ = database.ExecContext(context.Background(), `DELETE FROM otp_challenges WHERE phone = $1`, phone)
		_, _ = database.ExecContext(context.Background(), `DELETE FROM "user" WHERE phone = $1`, phone)
	})

	first := startChallenge(t, service, phone)
	oldCode := sms.Code(phone)
	immediate := sendAuthRequest(t, service.StartPhoneOtp, http.MethodPost, "/api/v1/auth/otp/start", "http://localhost:3000", transport.StartPhoneOtpRequest{Phone: phone})
	if immediate.Code != http.StatusTooManyRequests {
		t.Fatalf("cooldown status = %d", immediate.Code)
	}
	clock.now = clock.now.Add(otpCooldown + time.Second)
	second := startChallenge(t, service, phone)
	if second == first || sms.Code(phone) == oldCode {
		t.Fatal("resend did not replace the code")
	}
	oldVerify := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: first, Code: oldCode})
	if oldVerify.Code != http.StatusUnauthorized || len(oldVerify.Result().Cookies()) != 0 {
		t.Fatalf("invalidated code status = %d", oldVerify.Code)
	}

	clock.now = clock.now.Add(otpCooldown + time.Second)
	expiredID := startChallenge(t, service, phone)
	expiredCode := sms.Code(phone)
	clock.now = clock.now.Add(otpTTL + time.Second)
	expired := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: expiredID, Code: expiredCode})
	if expired.Code != http.StatusUnauthorized || len(expired.Result().Cookies()) != 0 {
		t.Fatalf("expired code status = %d", expired.Code)
	}

	clock.now = clock.now.Add(otpCooldown + time.Second)
	attemptID := startChallenge(t, service, phone)
	correct := sms.Code(phone)
	for attempt := 0; attempt < otpMaxAttempts; attempt++ {
		wrong := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: attemptID, Code: "111111"})
		if wrong.Code != http.StatusUnauthorized || len(wrong.Result().Cookies()) != 0 {
			t.Fatalf("attempt %d status = %d", attempt, wrong.Code)
		}
	}
	pastLimit := sendAuthRequest(t, service.VerifyPhoneOtp, http.MethodPost, "/api/v1/auth/otp/verify", "http://localhost:3000", transport.VerifyPhoneOtpRequest{ChallengeId: attemptID, Code: correct})
	if pastLimit.Code != http.StatusUnauthorized || len(pastLimit.Result().Cookies()) != 0 {
		t.Fatalf("exhausted code status = %d", pastLimit.Code)
	}

	for start := 4; start < otpDailyLimit; start++ {
		clock.now = clock.now.Add(otpCooldown + time.Second)
		startChallenge(t, service, phone)
	}
	clock.now = clock.now.Add(otpCooldown + time.Second)
	limited := sendAuthRequest(t, service.StartPhoneOtp, http.MethodPost, "/api/v1/auth/otp/start", "http://localhost:3000", transport.StartPhoneOtpRequest{Phone: phone})
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("daily limit status = %d body=%s", limited.Code, limited.Body.String())
	}
}

func startChallenge(t *testing.T, service *Service, phone string) string {
	t.Helper()
	started := sendAuthRequest(t, service.StartPhoneOtp, http.MethodPost, "/api/v1/auth/otp/start", "http://localhost:3000", transport.StartPhoneOtpRequest{Phone: phone})
	if started.Code != http.StatusOK {
		t.Fatalf("start status = %d body=%s", started.Code, started.Body.String())
	}
	var challenge transport.StartPhoneOtpResponse
	if err := json.Unmarshal(started.Body.Bytes(), &challenge); err != nil || challenge.ChallengeId == "" {
		t.Fatalf("decode challenge: %v", err)
	}
	return challenge.ChallengeId
}

type movingClock struct{ now time.Time }

func (c *movingClock) Now() time.Time { return c.now }
