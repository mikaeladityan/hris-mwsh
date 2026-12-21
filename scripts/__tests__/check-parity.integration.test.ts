import { test, expect } from "bun:test";

test("check-parity on the real repo: enum clean, no module-parity warns, exit 0 without --strict", async () => {
  const proc = Bun.spawnSync(["bun", "scripts/check-parity.ts"], { cwd: `${import.meta.dir}/../..` });
  const out = proc.stdout.toString();
  expect(out).toContain("enum-parity: 0 error");
  expect(out).toContain("enum-inline: 0 error");
  expect(out).toContain("module-parity: 0 warn");
  expect(proc.exitCode).toBe(0);
});

test("check-parity --strict passes with 0 warns (allowlist covers settings)", () => {
  const proc = Bun.spawnSync(["bun", "scripts/check-parity.ts", "--strict"], { cwd: `${import.meta.dir}/../..` });
  expect(proc.exitCode).toBe(0);
});
