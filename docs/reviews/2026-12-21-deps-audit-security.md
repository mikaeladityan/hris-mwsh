# Security review: deps-audit (Fast security check)

Branch: `chore/deps-audit`. Reviewed diff: `git diff origin/staging..HEAD` (ebbeb2d..HEAD).
Skills: backend-security-review and frontend-security-review (Fast security check, `docs/ai-development-flow.md` §2.1). Reviewer: claude:opus-5-5 (this session).

Scope: apps/api and apps/web (production source `apps/api/src/lib/csv.ts`; dependency manifests `package.json`, `apps/api/package.json`, `apps/web/package.json`, `bun.lock`)

## Checklist coverage

- S08 (dependencies): `bun run check:audit` exit 0: "No vulnerabilities found (checked 695 packages, 2 ignored)". `bun audit --production` exit 0: "No vulnerabilities found (checked 406 packages)".
- Advisories fixed: vite 8.3.5 → 8.3.7 (GHSA-p4f5-76q4-ffq7, critical); cross-spawn 7.0.6 → 7.1.1 (critical, 2 high); ws 8.21.3 → 8.23.0 (high); semver 7.8.5 → 7.8.6 and 6.3.1 → 6.3.2 (moderate); minimatch 11.0.9 → 11.0.10 (low); unzipper 0.10.14 and glob 7.2.3 removed with `exceljs` (high, moderate).
- Ignore rows: GHSA-g3hv-75wg-m249 (existing) and GHSA-c859-jr93-m5j4 (new), both `minimatch` 10.2.6 of `archunit` 2.5.5, dev only. The user accepted the new row (plan Clarification C1). The `--ignore` list of `check:audit` matches the two table rows of `backend-dev-flow/references/dependencies.md`.
- Overrides: `semver@>=7.0.0 <7.8.6` → 7.8.6 keeps the semver 6.x consumers on 6.x (`bun pm why semver`: 7.8.6 and 6.3.2).
- frontend-security-review, new packages: no new package in `apps/web`; only the `vite` range moves to `^8.3.7` (the dev server RCE fix). `check:audit` has no high or critical advisory. No file under `apps/web/src` changes.
- Source change: `apps/api/src/lib/csv.ts` loses `workbookToCsvBuffer` and the `exceljs` import. No caller existed (`rg -n "workbookToCsvBuffer|lib/csv" apps/api/src apps/api/scripts`: only the module and its test, which does not call the function). No route, permission, query, input validation, response, log, or secret changes. A01–A10 and API1–API10 of `owasp.md`: n/a, except A06/A03:2025 supply chain (covered above).

Findings: 0

Remediation: none needed.

## Verification

| Command | Exit | Last output |
| --- | --- | --- |
| `bun run check:audit` | 0 | No vulnerabilities found (checked 695 packages, 2 ignored) |
| `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/api gate` | 0 | tsc --noEmit clean; 79 tests pass |
| `bun run --cwd apps/api test` | 0 | 1169 pass, 0 fail (4 workers) |
| `NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web gate` | 0 | 112 files, 836 tests pass |
| `bun run --cwd apps/web test:ui` | 0 | 61 files, 335 tests pass |
| `bun run --cwd apps/web build` | 0 | nitro build done |

Re-review: not needed (0 findings). Evidence written at HEAD after commit 42c3ff9; `bun run check:security` runs on the commit that adds this file.

Status: PASS
