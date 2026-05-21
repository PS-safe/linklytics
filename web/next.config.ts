import type { NextConfig } from "next";

// In dev the browser talks to the Next origin only; /api/* is proxied to the Go
// service so the session cookie stays same-origin (no CORS). In prod, point
// API_ORIGIN at the deployed API (or front both behind one domain).
const apiOrigin = process.env.API_ORIGIN ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiOrigin}/:path*` }];
  },
};

export default nextConfig;
