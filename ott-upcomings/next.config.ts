import type { NextConfig } from 'next'

const nextConfig: NextConfig = {
  poweredByHeader: false,
  experimental: {
    goRoutes: true,
  },
}

export default nextConfig
