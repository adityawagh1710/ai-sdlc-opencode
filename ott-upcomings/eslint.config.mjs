import { defineConfig, globalIgnores } from 'eslint/config'
import nextVitals from 'eslint-config-next/core-web-vitals'
import nextTs from 'eslint-config-next/typescript'
import jsxA11y from 'eslint-plugin-jsx-a11y'
import tseslint from 'typescript-eslint'

const strictTsRules = Object.assign({}, ...tseslint.configs.strict.map((c) => c.rules ?? {}))

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,
  {
    name: 'project/strict',
    files: ['**/*.{ts,tsx,mts,cts}'],
    rules: {
      ...strictTsRules,
    },
  },
  {
    name: 'project/a11y-and-safety',
    files: ['**/*.{js,jsx,mjs,ts,tsx}'],
    rules: {
      ...jsxA11y.flatConfigs.recommended.rules,
      'react/no-danger': 'error',
      'no-eval': 'error',
      'no-implied-eval': 'error',
    },
  },
  globalIgnores([
    '.next/**',
    'out/**',
    'build/**',
    'next-env.d.ts',
    'coverage/**',
    'playwright-report/**',
    'test-results/**',
  ]),
])

export default eslintConfig
