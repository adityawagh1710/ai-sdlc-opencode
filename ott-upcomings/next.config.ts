import type { NextConfig } from 'next'

const nextConfig: NextConfig = {
  // The Docker image runs .next/standalone (docs/deployment.md); next start ignores this.
  output: 'standalone',
  reactCompiler: true,
  images: {
    remotePatterns: [{ protocol: 'https', hostname: 'image.tmdb.org', port: '', pathname: '/t/p/**', search: '' }],
    formats: ['image/avif', 'image/webp'],
    minimumCacheTTL: 604800,
    dangerouslyAllowSVG: false,
    maximumRedirects: 0,
  },
  poweredByHeader: false,
  experimental: {
    goRoutes: true,
  },
}

export default nextConfig
