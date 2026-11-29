import "server-only";

import { headers } from "next/headers";

export type AppSession = {
  user: {
    id: string;
    name: string;
    email: string;
    phone?: string;
  };
};

export async function getServerSession(): Promise<AppSession | null> {
  const headerStore = await headers();
  const cookie = headerStore.get("cookie");
  if (!cookie) {
    return null;
  }
  const origin = process.env.BACKEND_HTTP_ORIGIN ?? "http://127.0.0.1:8080";
  const response = await fetch(`${origin}/api/v1/auth/session`, {
    headers: { cookie },
    cache: "no-store",
  });
  if (!response.ok) {
    return null;
  }
  const body = (await response.json()) as AppSession | null;
  if (!body?.user?.id) {
    return null;
  }
  return body;
}
