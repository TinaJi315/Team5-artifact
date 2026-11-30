import type { NextConfig } from "next";

// The Go API runs separately; the browser only talks to this site, so session cookies stay first-party.
const api = (process.env.API_URL || "http://127.0.0.1:8090").replace(/\/+$/, "");

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  async rewrites() {
    return [
      { source: "/api/:path*", destination: `${api}/api/:path*` },
      { source: "/uploads/:path*", destination: `${api}/uploads/:path*` },
    ];
  },
};

export default nextConfig;
