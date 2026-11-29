import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  /* config options here */
  transpilePackages: ["@platform/ui", "@platform/api-client"],
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
    "globals.css": { loaders: ["@tailwindcss/turbopack"] },

      },
    },
  };

export default nextConfig;

