---
name: frontend-verify
description: 'Required gate before apps/web work is done (BFF): contract checks, web gate, logic and UI suites, build, route tree, canonical greps, check:security, and bun audit, reported exactly. Use before "selesai", a commit, or a PR, and for "CI lolos?".'
---

# Frontend Quality Gate

"Done" is valid only with output from commands run in this session. A one-line change can break
a type against the generated contract, a convention rule, a layer boundary, or the SSR build.

The script names come from `apps/web/package.json` and the root `package.json` (checked
2026-12-21). If a script is missing or behaves differently, fix this skill and
`frontend-dev-flow/references/setup.md` first. Never invent a second command here.

## Bounded verification

`docs/conventions/testing-policy.md` → Bounded execution and verification owns the rules. They
cover affected tests while working, the full gate once at the end, evidence reuse, and doc-only changes.

- Affected frontend tests: `bun run --cwd apps/web test:logic src/test/<module>`.

## Full gate (stop at the first failure and fix it)

Run every command from the repo root. Shell state does not persist between tool calls, so name
the package with `--cwd` instead of changing directory.

Parity in step 0: a Full `fe` worktree can run before the `be` track merges. There, run
`bun run check:parity` instead of the strict line (feature-plan rule 2). Enum mismatches still
fail there; only module parity warns. Run the strict line after the merge.

```bash
# 0. Contract — required when packages/contract or packages/shared changed (flow §6.2).
#    The contract gate bundles the spec, generates the TypeScript and Go files, and runs
#    git diff --exit-code on them, so stage or commit the generated files first.
bun run --cwd packages/contract gate
bun run --cwd packages/shared gate
bun scripts/check-parity.ts --strict     # contract enums ↔ database enums, BE ↔ FE module parity (as CI)

# 1. Conventions, architecture, types. `check` = check:conventions (ts-morph F001-F008, FA01, FA02, FA05, FA06, FD04, FS1)
#    + check:arch (Vitest + archunit: FL1-FL3, FN1, FA01b, F005 contract, palette DS-C01/C03/C04/T01)
#    + typecheck (tsc --noEmit). The generated `packages/contract/src/api.gen.ts` is committed,
#    so tsc needs no build of the Go API.
NODE_OPTIONS=--max-old-space-size=8192 bun run --cwd apps/web check   # check includes tsc; the heap stops the OOM

# 2. Lint — apps/web has no ESLint or Prettier. Step 1 and review cover the lint-type rules.

# 3. Tests — logic (services, queries, hooks, schemas, helpers), then UI (component tests, jsdom).
bun run --cwd apps/web test:logic
bun run --cwd apps/web test:ui --maxWorkers=2   # report the host load; rerun only a pure timeout once (L534)

# 4. Production build — vite build with nitro. Required when routes, vite.config.ts, the root
#    route, or dependencies changed (AGENTS.md → Definition of done).
bun run --cwd apps/web build

# 5. Route tree — the router plugin writes apps/web/src/routeTree.gen.ts. It is tracked.
git ls-files --error-unmatch apps/web/src/routeTree.gen.ts
git status --porcelain -- apps/web/src/routeTree.gen.ts

# 6. Canonical greps (6a–6i) on lines added since the merge base with the PR base (`bun scripts/base-branch.ts`).
#    The fetch step updates the PR base ref. A failed fetch or a missing ref exits 1 (base-branch.ts),
#    and the && chain skips the greps. Run alone, verify-greps exits 2 when it finds no merge base.
#    Own tool call.
#    Add --include-ui when the diff touches src/components/ui/** (DS-S01 is gated there too).
bun scripts/base-branch.ts --fetch --require >/dev/null && bun .agents/skills/frontend-verify/scripts/verify-greps.ts

# 7. Security scan + evidence file (CI job SECURITY QUALITY, flow §7).
#    The scan reads committed refs only. Commit source and evidence before running it (L158).
#    --fetch --require exits 1 on a failed fetch or a missing PR base ref; the && chain then skips the scan.
base=$(bun scripts/base-branch.ts --fetch --require) && mb=$(git merge-base "$base" HEAD) && \
  bun run check:security -- --base "$mb" --head HEAD
#    Then follow the scan loop of backend-code-review/references/gate-protocol.md.

# 8. Dependencies — required when a package.json or bun.lock changed.
#    bun audit with the ignores recorded in backend-dev-flow/references/dependencies.md.
bun run check:audit
```

Pin every dependency specifier in `package.json` to a version; never commit `latest` (L064).
After `bun add`, run `bun install --frozen-lockfile` before the commit; regenerate the lock when it fails (L264).

`bun run --cwd apps/web gate` runs steps 1 and the logic tests in one call (`check` +
`test:logic`). CI (`.github/workflows/sop-gate.yml`) runs the `gate` through Turbo and
`test:ui` as the separate `frontend-ui` job.

Notes:

- **Step 1.** `check:conventions` exits 1 only on `error` rules (F001, F002, F004, F007, F008, FS1, FA01, FA02, FA05, FA06, FD04).
  F003 and F006 print `warn` lines and never fail. F005 is an `error` for an import of a `Response…` or `Param…` name from
  `@hris/shared`, a re-export of a shared schema, and an exported derivative type. It is a `warn` for a local schema mirror. A new `warn` line in a file you
  changed is still a review finding (FA08, FT02, FT03).
- **Step 5.** A modified `routeTree.gen.ts` means the routes changed. Keep it in the same commit
  as the route change. On a fully committed branch (`branch-finish`), the status line must be
  empty. Never edit the file by hand.
- **Step 6.** The script header documents the scope and the flags (`--base`, `--all`,
  `--include-ui`). `--all` audits every line; legacy hits are expected, so report them only. A legacy line that you edit becomes an added line: fix it in the same change.
  `--include-ui` is required when the diff touches `src/components/ui/**` (DS-S01). The script
  test runs with `bun test ./.agents/skills/frontend-verify/scripts/verify-greps.test.ts`.
- **Checks 6a–6i.** 6a FU02/DS-C01 palettes. 6b FU02/DS-C02 hex, `rgb()`, `hsl()`, `oklch()`
  literals. 6c FU01/FF08/DS-N01–N02 native controls, raw `<button>` / `<table>`, `confirm()`,
  `title=` tooltips in features and routes. 6d FD05 deprecated Query methods
  (`ensureQueryData`, `fetchQuery`, `prefetchQuery`, infinite forms). 6e FA02 a `<name>Fn` server function call,
  `fetch`, or `axios` outside `*.service.ts` (`*.functions.ts` and `file-upload.ts` are exempt). 6f FS02 tokens in Web Storage,
  `document.cookie`. 6g DS-S01 radius outside the `--radius` scale and DS-C06 `bg-` / `text-` /
  `border-` white or black. 6h `toLocaleString()` or `Intl.NumberFormat()` without a locale (L017). 6i a bare CSS variable in a
  Tailwind arbitrary value, such as `w-[--x]` (L047). Print builders (`*-print.ts`, `print-report`) are exempt from 6a–6c
  and 6g (DS-P01). Test files are exempt except from 6d.
- **Step 7.** The scan diffs the merge base of the PR base and `HEAD` against `HEAD`.
  Without `--base`, the script uses `GITHUB_BASE_SHA`, then the PR base (flow §2.0.1), then local `main`. A change to
  production source under `apps/web/src/` needs the evidence file
  `docs/reviews/YYYY-MM-DD-<topic>-fe-security.md` from
  `frontend-security-review`. It also scans for FSEC001–FSEC004 (Web Storage tokens,
  `dangerouslySetInnerHTML`, secret-like `VITE_*` names, unguarded redirects). The BFF checks (CSRF, CSP, cookie flags)
  are not in the scan; the review and `apps/web/src/test/lib/start.wiring.test.ts` cover them.
- **a11y.** No a11y lint runs. UI tests and review cover FU05.

Browser and Playwright checks are not part of this gate. They run only after the user says yes
(FQ06, `frontend-testing` → Browser and E2E gate).
When a browser check runs, compare the screenshot with the mockup the user chose, cell by cell,
before you report the change (L018).

Steps 0, 4, and 8 may be skipped only when clearly irrelevant. Exception: `bug-fix` §7 skips
step 7 on its first verify run, before the security review writes the evidence file. State each
skip reason.

## Fixing failures

| Fails at | Usual cause | Action |
|---|---|---|
| contract gate / shared gate / parity | Contract, generated file, or enum drift | Fix `packages/contract/openapi/` first, generate again (`backend-module`, `backend-endpoint`); rerun step 0 |
| check: F001 | `any`, `as any`, `Record<string, any>`, `Function` | Contract DTO, Zod `safeParse` for a form, or a narrow type (FT01, FT03) |
| check: F002 | `useMutation` in a hook not named `useForm*` / `useAction*` | Rename the hook (FD10) |
| check: F004 | `useMutation` without generics | `useMutation<ResponseDTO, ApiClientError, RequestDTO>` (FT09) |
| check: F007 | `z.coerce.*` | Convert at the form boundary; `zQueryNumber` / `zQueryBool` for URL values (FF04) |
| check: F008 | A column with a renderer `header` and no `meta.label` | Add `meta: { label: "<header text>" }` (FU09) |
| check: FS1 | Import of another feature's `.service.ts` | Import its queries or hook instead (FA03) |
| check: FA01, FA02, FA05, FA06, FD04 | Route file helper; a `*Fn` call outside a service; `../../` import; literal query key; `.parse(search)` | The rule text in `frontend-dev-flow/references/rules.md` |
| check:arch FL1–FL3 | A lower layer imports an upper layer | Move the code down a layer (FA04) |
| check:arch FN1 | Dotted file name repeats an ancestor folder | Rename to the leaf prefix (FA09) |
| check:arch palette | Palette class, Gold/Zinc name, solid surface without its foreground, other font | Semantic token from `src/styles.css` (FU02) |
| typecheck: property does not exist on a contract DTO | Contract changed | Follow the new contract field names; never loosen the type (FT02) |
| typecheck: a form schema fails its `satisfies` | The contract request changed | Update the form schema and converter (`frontend-forms`) |
| typecheck: `labels.ts` misses a key | New enum value in the contract | Add the Indonesian label (FU07) |
| typecheck: cannot find `./routeTree.gen` | Route tree not generated | Run `bun run --cwd apps/web build` or `dev` once; commit the file (step 5) |
| test:logic or test:ui | Mock, query client, jsdom, or wait problem | `frontend-testing` → Flaky or failing tests |
| Vitest fails on a Zod import | Bun does not override a Node shebang; the child runs under a wrong runtime | Run the tool under a Node version from its `engines`. Do not add `--bun` without a check (L079) |
| build: nitro error | `nitro` is a pinned nightly | Check the pinned version in `apps/web/package.json`; update it on purpose only |
| build: stale output after an env change | Turbo cache misses a gitignored env file | List the env file as a Turbo task input and its vars as `env` in `turbo.json` (L028) |
| step 5 prints `error: pathspec` | Route tree untracked | `git add apps/web/src/routeTree.gen.ts` |
| step 6a or 6b | Palette class or color literal | Semantic token (FU02); a new color is a token in `src/styles.css` first |
| step 6c | Native control | shadcn replacement from `docs/DESIGN.md` → DS-N02 (FU01, FF08) |
| step 6d | Deprecated Query method | `context.queryClient.query({ ...opts, staleTime: "static" })` (FD05) |
| step 6e | Server function call, `fetch`, or `axios` outside a service | Move it into `<feature>.service.ts` and call it through the query factory or a hook (FA02) |
| step 6f | Token or session data in Web Storage, or `document.cookie` | The tab holds no token; the session cookie is `HttpOnly` and set by the server (FS02) |
| step 6g | Radius or white/black utility | `rounded-sm|md|lg|full`; `bg-card`, `text-primary-foreground` (DS-S01, DS-C06) |
| step 6i | `w-[--x]` compiles to `width: --x` | `style={{ width: "var(--x)" }}` like the shared form components, or `w-(--x)` (L047) |
| check:security EVIDENCE | No evidence file for the web scope | Run `frontend-security-review`; it writes the file |
| check:audit | Vulnerable package | Update it; if no fix exists, tell the user and record the risk (`backend-dev-flow/references/dependencies.md` → Audit ignores) |

Never fix the gate with `// @ts-ignore`, a bare `@ts-expect-error`, a convention exemption
without a reason, `.skip`, `.only`, removed assertions, a narrowed grep, or relaxed config
(FT01, FQ05).

## Report

```
Frontend verification:
- contract ⏭️ skipped — packages/contract and packages/shared unchanged
- check ✅ (conventions: 0 errors, 2 warn in untouched files; arch ✅; typecheck ✅)
- test:logic ✅ (412 passed)  test:ui ✅ (96 passed)
- build ✅
- route tree ✅ tracked, regenerated, staged with the route change
- greps 6a–6i ✅ no hit (37 added lines)
- check:security ✅ PASS (evidence docs/reviews/2026-12-21-leave-type-fe-security.md)
- bun audit ⏭️ skipped — no dependency change
- browser ⏭️ skipped — not requested
Lessons: L033 written (lessons.ts check ✅)
```

`Lessons:` line: `../backend-code-review/references/gate-protocol.md` → Report rules.

Copy counts and messages from the real output. If any step failed or could not run
(dependencies not installed, no `apps/web/.env`, contract not built), put that in the first
line and do not call the work done.
