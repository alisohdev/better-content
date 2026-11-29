import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

import { GET, POST } from "@/app/api/auth/[...all]/route";

describe("retired authentication routes", () => {
  it("does not let the Better Auth catch-all establish a session", async () => {
    const getResponse = await GET();
    const postResponse = await POST();
    expect(getResponse.status).toBe(404);
    expect(postResponse.status).toBe(401);
    expect(getResponse.headers.get("set-cookie")).toBeNull();
    expect(postResponse.headers.get("set-cookie")).toBeNull();
  });

  it("asks the sign-in screen for a phone and a code, not a password", () => {
    const form = readFileSync("src/components/auth/auth-form.tsx", "utf8");
    const route = readFileSync("src/app/api/auth/[...all]/route.ts", "utf8");
    expect(form).toContain('name="phone"');
    expect(form).toContain('name="code"');
    expect(form).not.toContain("type=\"password\"");
    expect(form).not.toContain("password");
    expect(route).not.toContain("better-auth");
  });
});
