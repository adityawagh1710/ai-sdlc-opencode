import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  resolve: { alias: { '@': fileURLToPath(new URL('.', import.meta.url)) } },
  test: {
    include: ['**/*.test.{ts,tsx}'],
    exclude: ['node_modules/**', '.next/**', 'e2e/**', 'openspec/**'],
    coverage: {
      provider: 'v8',
      include: [
        'instrumentation.ts',
        'app/**/*.{ts,tsx}',
        'lib/**/*.{ts,tsx}',
        'components/**/*.{ts,tsx}',
        'scripts/**/*.{ts,mts}',
        // The unit-tested .mjs modules; the other scripts are CI tools that run against real stacks.
        'scripts/{scheduler,start,ci-changes}.mjs',
      ],
      exclude: [
        '**/*.test.{ts,tsx}',
        '**/*.d.ts',
        // Next.js entry files run inside the framework; e2e covers them against the production build.
        'app/**/{layout,page,loading,error,not-found}.tsx',
        'app/**/route.ts',
      ],
      // json-summary feeds scripts/check-coverage-nonempty.mjs.
      reporter: ['text-summary', 'lcov', 'json-summary'],
      thresholds: {
        lines: 80,
        branches: 80,
        functions: 80,
        statements: 80,
      },
    },
  },
})
