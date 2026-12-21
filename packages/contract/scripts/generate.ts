// Contract generator (ADR 0032 §1, §4, §7). Run after `redocly bundle`.
//   1. openapi.bundled.yaml -> src/api.gen.ts (openapi-typescript).
//   2. permissions.yaml     -> src/permissions.gen.ts.
//   3. openapi.bundled.yaml -> apps/api/internal/contract/api.gen.go (oapi-codegen, pinned with
//      `go tool` in apps/api/go.mod; ADR 0032 §2, §8).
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

// The config file sits next to the output, so the paths in it are relative to that folder.
const goContractDir = join(ROOT, "../../apps/api/internal/contract");
const goResult = Bun.spawnSync(
  ["go", "tool", "oapi-codegen", "-config", "oapi-codegen.yaml", join(ROOT, "openapi.bundled.yaml")],
  { cwd: goContractDir, stdout: "inherit", stderr: "inherit" },
);
if (goResult.exitCode !== 0) process.exit(goResult.exitCode ?? 1);
