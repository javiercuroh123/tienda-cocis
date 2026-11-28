import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  output: "standalone",
  // En desarrollo, /api va al backend por el mismo origen para que la cookie de sesión
  // funcione igual que en EC2 (allí Caddy enruta /api al backend).
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${process.env.BACKEND_URL ?? "http://localhost:8080"}/api/:path*` }];
  },
};

export default nextConfig;
