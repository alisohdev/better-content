"use client";

import { useRouter } from "@/i18n/navigation";
import { startPhoneOtp, verifyPhoneOtp } from "@/lib/auth/client";
import { useTranslations } from "next-intl";
import { useState } from "react";

export function AuthForm() {
  const router = useRouter();
  const t = useTranslations("Auth");
  const [phone, setPhone] = useState("");
  const [code, setCode] = useState("");
  const [challengeId, setChallengeId] = useState("");
  const [formError, setFormError] = useState<"phone" | "code" | "limited" | "generic">();
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFormError(undefined);
    setIsSubmitting(true);
    try {
      if (!challengeId) {
        const started = await startPhoneOtp(phone.trim());
        if (!started.challengeId) {
          setFormError("generic");
          return;
        }
        setChallengeId(started.challengeId);
        return;
      }
      await verifyPhoneOtp(challengeId, code.trim());
      router.replace("/dashboard");
    } catch (error) {
      const message = error instanceof Error ? error.message : "";
      if (message === "limited") setFormError("limited");
      else if (message === "code" || message === "start")
        setFormError(message === "start" ? "phone" : "code");
      else setFormError("generic");
    } finally {
      setIsSubmitting(false);
    }
  }

  const inputClassName =
    "mt-2 h-11 w-full rounded-lg border bg-background px-3 text-base shadow-sm outline-none transition-colors placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/30 disabled:cursor-not-allowed disabled:opacity-60";

  return (
    <form aria-busy={isSubmitting} className="space-y-5" noValidate onSubmit={handleSubmit}>
      <div>
        <label className="text-sm font-medium text-foreground" htmlFor="auth-phone">
          {t("phoneLabel")}
        </label>
        <input
          autoComplete="tel"
          className={inputClassName}
          disabled={isSubmitting || Boolean(challengeId)}
          id="auth-phone"
          inputMode="tel"
          name="phone"
          onChange={(event) => setPhone(event.target.value)}
          required
          type="tel"
          value={phone}
        />
      </div>
      {challengeId ? (
        <div>
          <label className="text-sm font-medium text-foreground" htmlFor="auth-code">
            {t("codeLabel")}
          </label>
          <input
            autoComplete="one-time-code"
            className={inputClassName}
            disabled={isSubmitting}
            id="auth-code"
            inputMode="numeric"
            maxLength={6}
            name="code"
            onChange={(event) => setCode(event.target.value)}
            required
            type="text"
            value={code}
          />
        </div>
      ) : null}
      {formError ? (
        <p className="text-sm text-destructive" role="alert">
          {t(
            formError === "phone"
              ? "invalidPhone"
              : formError === "code"
                ? "invalidCode"
                : formError === "limited"
                  ? "limited"
                  : "generic",
          )}
        </p>
      ) : null}
      <button
        className="inline-flex h-11 w-full items-center justify-center rounded-lg bg-primary px-4 text-sm font-medium text-primary-foreground disabled:opacity-60"
        disabled={isSubmitting}
        type="submit"
      >
        {isSubmitting ? t("submitting") : challengeId ? t("verifyAction") : t("sendCodeAction")}
      </button>
    </form>
  );
}
