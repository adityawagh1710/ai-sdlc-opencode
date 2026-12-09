import type { NextConfig } from 'next'

const nextConfig: NextConfig = {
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
