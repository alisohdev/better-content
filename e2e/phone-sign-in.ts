import { randomInt } from "node:crypto";
import { readFile, rm } from "node:fs/promises";
import { join } from "node:path";

import { expect, type Page } from "@playwright/test";
import { Client } from "pg";

import { getE2eDatabaseUrl } from "../src/db/e2e-environment";

let nextClientIp = 20;

const labels = {
  en: { phone: "Mobile number", code: "One-time code", send: "Send code", verify: "Sign in" },
  fa: { phone: "شماره همراه", code: "کد یک‌بارمصرف", send: "ارسال کد", verify: "ورود" },
} as const;

export function nextPhone(): string {
  // Playwright restarts the worker after a failure, so a process-local counter
  // repeats the same number and the next sign-in hits the one-minute cooldown.
  return "09" + String(randomInt(100_000_000, 1_000_000_000));
}

export function canonicalPhone(localPhone: string): string {
  return "+98" + localPhone.slice(1);
}

export async function signInWithPhone(
  page: Page,
  options: Readonly<{ email?: string; locale?: "en" | "fa"; localPhone?: string }>,
): Promise<string> {
  const locale = options.locale ?? "en";
  const localPhone = options.localPhone ?? nextPhone();
  const copy = labels[locale];
  nextClientIp = (nextClientIp % 200) + 21;
  await page.setExtraHTTPHeaders({ "x-forwarded-for": `192.0.2.${nextClientIp}` });
  try {
    await page.goto(`/${locale}/sign-in`);
    await page.getByLabel(copy.phone).fill(localPhone);
    await clearMockCode(localPhone);
    await page.getByRole("button", { name: copy.send }).click();
    const codeField = page.getByLabel(copy.code);
    const failure = page.getByRole("alert").filter({ hasText: /.+/ });
    await expect(codeField.or(failure)).toBeVisible();
    if (!(await codeField.isVisible())) {
      throw new Error(
        `Phone sign-in did not send a code: ${(await failure.allInnerTexts()).join(" ")}`,
      );
    }
    await codeField.fill(await readMockCode(localPhone));
    await page.getByRole("button", { name: copy.verify }).click();
    await expect(page).toHaveURL(new RegExp(`/${locale}/dashboard$`));
    if (options.email && !options.localPhone) {
      await assignEmail(localPhone, options.email);
    }
    return localPhone;
  } finally {
    // This header is for the sign-in request only. Leaving it on the page makes
    // the browser send it to the asset store, and that cross-origin PUT fails
    // the preflight because the store does not allow the header.
    await page.setExtraHTTPHeaders({});
  }
}

export async function clearMockCode(localPhone: string): Promise<void> {
  const directory = process.env.OTP_MOCK_DIR;
  if (!directory) {
    throw new Error("OTP_MOCK_DIR is required to read the development one-time code.");
  }
  await rm(join(directory, canonicalPhone(localPhone).slice(1)), { force: true });
}

export async function readMockCode(localPhone: string): Promise<string> {
  const directory = process.env.OTP_MOCK_DIR;
  if (!directory) {
    throw new Error("OTP_MOCK_DIR is required to read the development one-time code.");
  }
  const file = join(directory, canonicalPhone(localPhone).slice(1));
  await expect.poll(async () => readFile(file, "utf8").catch(() => "")).not.toEqual("");
  return (await readFile(file, "utf8")).trim();
}

export async function agePhoneChallenges(localPhone: string): Promise<void> {
  const client = new Client({ connectionString: getE2eDatabaseUrl(process.env) });
  await client.connect();
  try {
    await client.query(
      `UPDATE otp_challenges SET created_at = created_at - interval '2 minutes' WHERE phone = $1`,
      [canonicalPhone(localPhone)],
    );
  } finally {
    await client.end();
  }
}

async function assignEmail(localPhone: string, email: string): Promise<void> {
  const client = new Client({ connectionString: getE2eDatabaseUrl(process.env) });
  await client.connect();
  try {
    const updated = await client.query(`UPDATE "user" SET email = $1 WHERE phone = $2`, [
      email,
      canonicalPhone(localPhone),
    ]);
    if (updated.rowCount !== 1) {
      throw new Error("The phone sign-in did not create the expected user.");
    }
  } finally {
    await client.end();
  }
}
