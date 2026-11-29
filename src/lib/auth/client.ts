"use client";

export async function startPhoneOtp(phone: string): Promise<{ challengeId: string }> {
  const response = await fetch("/api/v1/auth/otp/start", {
    method: "POST",
    credentials: "include",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ phone }),
  });
  if (!response.ok) {
    throw new Error(response.status === 429 ? "limited" : "start");
  }
  return (await response.json()) as { challengeId: string };
}

export async function verifyPhoneOtp(challengeId: string, code: string): Promise<void> {
  const response = await fetch("/api/v1/auth/otp/verify", {
    method: "POST",
    credentials: "include",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ challengeId, code }),
  });
  if (!response.ok) {
    throw new Error(response.status === 401 ? "code" : "verify");
  }
}

export async function signOut(): Promise<void> {
  const response = await fetch("/api/v1/auth/sign-out", {
    method: "POST",
    credentials: "include",
  });
  if (!response.ok) {
    throw new Error("sign-out");
  }
}
