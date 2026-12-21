// Route coverage check (plan N2). It compares the operations of openapi.bundled.yaml (method + path)
// with the live Hono routes while the TypeScript API exists. It prints "<n> of <n> operations covered",
// or each missing and extra operation, and exits 1 on a difference.
//
// It imports the route trees, not `app.ts`: `app.ts` opens the database and Redis. The route modules need
// the env, so the script reads `apps/api/.env.test` first when the file exists (it never overrides a set value).
import { join } from "node:path";
import { existsSync, readFileSync } from "node:fs";
import { listOperations, readSpec } from "./lib.ts";

const ROOT = join(import.meta.dir, "..");
const API = join(ROOT, "../../apps/api");

function loadEnvFile(file: string): void {
  if (!existsSync(file)) return;
  for (const line of readFileSync(file, "utf8").split("\n")) {
    const match = /^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)\s*$/.exec(line);
    if (!match) continue;
    const [, name, raw] = match;
    if (name === undefined || raw === undefined || process.env[name] !== undefined) continue;
    process.env[name] = raw.replace(/^(['"])(.*)\1$/, "$2");
  }
}

interface HonoLike {
  routes: ReadonlyArray<{ method: string; path: string }>;
}

const toSpecPath = (path: string): string => path.replace(/:([A-Za-z0-9_]+)/g, "{$1}");

function collect(prefix: string, app: HonoLike): Set<string> {
  const found = new Set<string>();
  for (const route of app.routes) {
    if (route.method === "ALL") continue; // middleware registered with `use`
    found.add(`${route.method} ${toSpecPath(`${prefix}${route.path === "/" ? "" : route.path}`)}`);
  }
  return found;
}

loadEnvFile(join(API, ".env.test"));

const appRoutes = (await import(join(API, "src/modules/application/app.routes.ts"))).default as HonoLike;
const authRoutes = (await import(join(API, "src/modules/auth/auth.route.ts"))).default as HonoLike;

const live = new Set<string>([...collect("/api/app", appRoutes), ...collect("/api/auth", authRoutes)]);
const spec = new Set(
  listOperations(await readSpec(join(ROOT, "openapi.bundled.yaml"))).map((op) => `${op.method} ${op.path}`),
);

const missing = [...live].filter((key) => !spec.has(key)).sort();
const extra = [...spec].filter((key) => !live.has(key)).sort();
const covered = [...spec].filter((key) => live.has(key)).sort();

for (const key of covered) console.log(`ok       ${key}`);
for (const key of missing) console.log(`MISSING  ${key}  (a Hono route without a spec operation)`);
for (const key of extra) console.log(`EXTRA    ${key}  (a spec operation without a Hono route)`);

if (missing.length > 0 || extra.length > 0) {
  console.log(`${covered.length} of ${live.size} operations covered; ${missing.length} missing, ${extra.length} extra`);
  process.exit(1);
}
console.log(`${covered.length} of ${live.size} operations covered`);
process.exit(0);
