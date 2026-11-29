import { expect, test, type Page } from "@playwright/test";

import { agePhoneChallenges, clearMockCode, readMockCode, signInWithPhone } from "./phone-sign-in";

function emailFor(testName: string): string {
  return `${testName}-${crypto.randomUUID()}@example.test`;
}

async function signUp(page: Page, email: string) {
  await signInWithPhone(page, { email });

  const sessionCookie = (await page.context().cookies()).find(
    (cookie) => cookie.name === "better-auth.session_token",
  );

  expect(sessionCookie).toMatchObject({
    httpOnly: true,
    sameSite: "Lax",
    secure: false,
  });
}

test("sign-up provisions a workspace, persists the session, switches locale, and signs out", async ({
  page,
}) => {
  await page.goto("/en/sign-up");
  await expect(page).toHaveURL(/\/en\/sign-in$/);
  await signUp(page, emailFor("sign-up"));

  const banner = page.getByRole("banner");
  await expect(banner.getByText("Workspace", { exact: true })).toBeVisible();
  await expect(banner).toContainText("Personal workspace");
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(page.locator("html")).toHaveAttribute("dir", "ltr");

  await page.reload();
  await expect(page).toHaveURL(/\/en\/dashboard$/);
  await expect(page.getByRole("heading", { name: "Your foundation is ready." })).toBeVisible();

  await page.getByRole("link", { name: "فا", exact: true }).click();
  await expect(page).toHaveURL(/\/fa\/dashboard$/);
  await expect(page.locator("html")).toHaveAttribute("lang", "fa");
  await expect(page.locator("html")).toHaveAttribute("dir", "rtl");
  await expect(page.getByRole("heading", { name: "پایهٔ کار شما آماده است." })).toBeVisible();

  await page.getByRole("button", { name: "خروج" }).click();
  await expect(page).toHaveURL(/\/fa\/sign-in$/);

  await page.goto("/fa/dashboard");
  await expect(page).toHaveURL(/\/fa\/sign-in$/);
});

test("protected routes redirect in English and Persian without a redirect loop", async ({
  page,
}) => {
  const protectedRouteResponse = await page.goto("/en/dashboard");
  await expect(page).toHaveURL(/\/en\/sign-in$/);
  await expect(page.getByRole("heading", { name: "Welcome back." })).toBeVisible();
  expect(protectedRouteResponse?.headers()["x-content-type-options"]).toBe("nosniff");
  expect(protectedRouteResponse?.headers()["x-frame-options"]).toBe("DENY");

  await page.goto("/fa/dashboard");
  await expect(page).toHaveURL(/\/fa\/sign-in$/);
  await expect(page.getByRole("heading", { name: "خوش برگشتید." })).toBeVisible();
});

test("an existing user can sign in and an invalid code shows a safe error", async ({ page }) => {
  const email = emailFor("sign-in");
  const localPhone = await signInWithPhone(page, { email });
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/en\/sign-in$/);

  await agePhoneChallenges(localPhone);
  await clearMockCode(localPhone);
  await page.getByLabel("Mobile number").fill(localPhone);
  await page.getByRole("button", { name: "Send code" }).click();
  await page.getByLabel("One-time code").fill("000000");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByText("That code is not valid.", { exact: true })).toBeVisible();

  await page.getByLabel("One-time code").fill(await readMockCode(localPhone));
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/en\/dashboard$/);
});
