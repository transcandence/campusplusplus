import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  /* config options here */
  transpilePackages: ["@platform/api-client"],
  cacheComponents: true,
  partialPrefetching: true,
};

export default nextConfig;

