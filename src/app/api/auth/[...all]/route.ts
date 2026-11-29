import { NextResponse } from "next/server";

export function GET() {
  return NextResponse.json(null, { status: 404, headers: { "cache-control": "no-store" } });
}

export function POST() {
  return NextResponse.json(
    { code: "UNAUTHORIZED" },
    { status: 401, headers: { "cache-control": "no-store" } },
  );
}
