import { configDefaults, defineConfig, mergeConfig } from 'vitest/config'
import baseConfig from './vitest.config.ts'

// Existing component tests remain required even when new presentation TDD is optional.
export default mergeConfig(baseConfig, defineConfig({
  test: {
    include: ['**/*.{test,spec}.?(c|m)[jt]sx'],
    exclude: [
      ...configDefaults.exclude,
      '**/use.*.{test,spec}.?(c|m)[jt]sx',
      'src/test/arch/**',
    ],
  },
}))
