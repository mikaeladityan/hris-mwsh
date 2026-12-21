import { configDefaults, defineConfig, mergeConfig } from 'vitest/config'
import baseConfig from './vitest.config.ts'

// Hook tests use JSX providers but belong to the logic gate.
export default mergeConfig(baseConfig, defineConfig({
  test: {
    include: [
      '**/*.{test,spec}.?(c|m)[jt]s',
      '**/use.*.{test,spec}.?(c|m)[jt]sx',
    ],
    exclude: [...configDefaults.exclude, 'src/test/arch/**'],
  },
}))
