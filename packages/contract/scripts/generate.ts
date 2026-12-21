// Contract generator (ADR 0032 §1, §4, §7). Run after `redocly bundle`.
//   1. openapi.bundled.yaml -> src/api.gen.ts (openapi-typescript).
//   2. permissions.yaml     -> src/permissions.gen.ts.
// The Go files come with the first Go commit (ADR 0032 §8).
import { join } from "node:path";
import { loadCatalog, renderPermissionsTs } from "./lib.ts";

const ROOT = join(import.meta.dir, "..");

const catalog = await loadCatalog(join(ROOT, "permissions.yaml"));
await Bun.write(join(ROOT, "src/permissions.gen.ts"), renderPermissionsTs(catalog));

const result = Bun.spawnSync(
  [
    join(ROOT, "node_modules/.bin/openapi-typescript"),
    join(ROOT, "openapi.bundled.yaml"),
    "--output",
    join(ROOT, "src/api.gen.ts"),
  ],
  { cwd: ROOT, stdout: "inherit", stderr: "inherit" },
);
if (result.exitCode !== 0) process.exit(result.exitCode ?? 1);
