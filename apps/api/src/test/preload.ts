import { beforeAll, afterAll } from 'bun:test';
import { TEST_REDIS_PORT, workerDatabaseUrl } from './test-environment.js';

// ADR 0011 (BR3, AC4, AC5): under `bun test --parallel=<N>` Bun sets BUN_TEST_WORKER_ID before the
// preload body runs. Worker K then uses its own clone `<name>_w<K>` and index K of the test Redis on
// port 6380. This rewrite runs before the guard and before any import of src/config/env.ts.
// Bun evaluates this preload once per test file, so every step below must stay idempotent.
const workerId = process.env.BUN_TEST_WORKER_ID;
if (workerId) {
  const workerUrl = workerDatabaseUrl(process.env.DATABASE_URL ?? '', workerId);
  if (workerUrl) process.env.DATABASE_URL = workerUrl;
  process.env.REDIS_PORT = String(TEST_REDIS_PORT);
  process.env.REDIS_DB = workerId;
}

// Architecture/convention tests (src/test/arch/) are purely structural — they
// parse source files and must NOT require a database. When ARCH_ONLY=1 we skip
// the DB/Redis preload entirely and, crucially, avoid even importing ./setup.js:
// its transitive config/env import hard-fails (envalid) when DATABASE_URL is
// absent, e.g. in CI (sop-gate) where no .env is present.
const ARCH_ONLY = process.env.ARCH_ONLY === '1';
const MIGRATION_ONLY = process.argv.some((arg) => arg.includes('src/test/migration/'));

// Reject inherited development env before loading test modules or their hooks.
if (!ARCH_ONLY) {
  const { assertCurrentTestEnvironment } = await import('./test-environment.js');
  await assertCurrentTestEnvironment(MIGRATION_ONLY);
}

beforeAll(async () => {
  if (ARCH_ONLY || MIGRATION_ONLY) return;
  const { resetDatabase, flushRedis } = await import('./setup.js');
  await resetDatabase();
  await flushRedis();
});

afterAll(async () => {
  if (ARCH_ONLY || MIGRATION_ONLY) return;
  const { resetDatabase, flushRedis } = await import('./setup.js');
  await resetDatabase();
  await flushRedis();
});
