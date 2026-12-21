import { defineConfig } from 'vitest/config'

export default defineConfig({
  resolve: { tsconfigPaths: true },
  test: {
    // archunit's adapter extends the global expect with custom matchers.
    globals: true,
    // Hosted CI runners have limited CPU/memory; bound concurrent jsdom workers.
    maxWorkers: process.env.CI ? 2 : undefined,
    // Architecture scans can exceed Vitest's default timeout on cold CI runs.
    testTimeout: 30_000,
    setupFiles: ['./src/test/setup.ts'],
  },
})
