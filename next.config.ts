import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

const withNextIntl = createNextIntlPlugin("./src/i18n/request.ts");

const nextConfig: NextConfig = {
  agentRules: false,
  // Local browsers commonly use either hostname; permit both dev origins so
  // the client bundle hydrates and interactive controls remain functional.
  allowedDevOrigins: ["127.0.0.1"],
  // Browser tests use an independent Next.js build directory so they can run
  // beside a developer's local server without sharing its lock or cache.
  distDir: process.env.NEXT_DIST_DIR ?? ".next",
  async rewrites() {
    const origin = process.env.BACKEND_HTTP_ORIGIN ?? "http://127.0.0.1:8080";
    return [{ source: "/api/v1/:path*", destination: `${origin}/api/v1/:path*` }];
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
        ],
      },
    ];
  },
  turbopack: {
    root: process.cwd(),
  },
};

export default withNextIntl(nextConfig);
