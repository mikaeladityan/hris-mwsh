# Plan: login form fixes (issues #133 and #122)

Date: 2026-12-25 · Branch: `bugfix/login-form-fixes` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [auth](../modules/auth/README.md), [employee](../modules/employee/README.md) (BR42, BR43, BR57, BR58)

## Brief

- Goal: fix two bugs of the login form in `apps/web`. A submit before hydration puts the typed values in the URL (#133). An identifier with a space inside passes the form and gets a misleading error (#122).
- Expected result: no typed value reaches the URL before hydration. A space inside the identifier shows a field error and sends nothing.
- Non-goals: no API change, no contract change, no change to the edge-space trim (BR57), no change to `LOGIN_FAILED_MESSAGE` (BR43).

## Design

Tier check: both fixes stay in `apps/web` and `packages/shared`. No migration, no contract change, no new endpoint, no auth or session change in the API, no cross-module change. The tier stays Bug.

### #133 — the form sends a GET before hydration

- Symptom: a submit before the page script runs is a native GET. The fields go in the query string, so into history and access logs.
- Expected result: the issue's "Done when" list (the issue is the source; no module doc states it).
- Root cause **[Certain]**: `apps/web/src/features/auth/components/login-form.tsx:63` renders `<Form>` with no `method`, so the browser default is GET. `apps/web/src/components/ui/form/main.tsx:6-12` has no `method` prop either. The submit button is enabled in the server HTML (`login-form.tsx:111`, only `login.isPending` disables it), and `onSubmit` is attached only after hydration.
- Failing test first: a `test:ui` file renders the form with `renderToString` (it runs no effect, so it equals the HTML before hydration). It asserts `method="post"` on the form and `disabled` on the submit button. A second test renders with `render` and asserts the button is enabled after mount, and that the sign-in still sends.
- Smallest fix:
  1. `Form` takes an optional `method` prop and passes it to `<form>`.
  2. `LoginForm` sets `method="post"`.
  3. `LoginForm` holds a `ready` state, set in `useEffect`. The submit button is `disabled` until `ready`. A disabled default button also blocks submit by the Enter key.
- User action (not code): the issue asks to check the access logs of the servers for old entries and to change a found password. The user does this. The code change does not.
- Risk: with `method="post"` and no JavaScript, a POST to `/login` gets an error page from the router, not a sign-in. This is acceptable: the page needs JavaScript. The value is no longer in the URL.

### #122 — white space inside the identifier

- Symptom and trigger: the issue text (verified there on `staging`).
- Expected result: the field error "Email, nomor karyawan, atau username tidak boleh berisi spasi" and no request. The source is the issue's proposal; the module docs do not state it yet. This plan adds it as `LF-BR1` (below). The user confirms the text at the Plan stop.
- Root cause **[Certain]**: `packages/shared/src/auth/auth.schema.ts:7-12` (`RequestLoginSchema.identifier`) checks trim, length, and lower case only. Nothing refuses white space inside. No valid identifier holds one: email format, BR42 (employee number), BR58 (username).
- Failing test first: in `packages/shared/src/auth/auth.schema.test.ts`, an identifier with a space, a tab, or a no-break space inside fails with the message. Edge white space still passes and is trimmed. A UI test in `apps/web/src/test/auth/login-identifier.test.tsx` submits `staff. name@example.com` and expects the field error and no call of `mutateAsync`.
- Smallest fix: add `.refine((value) => !/\s/u.test(value), "Email, nomor karyawan, atau username tidak boleh berisi spasi")` after `.max(100)` and before `.transform`. `\s` covers the tab and the no-break space. The trim runs first, so edge spaces stay valid. The refine runs on the trimmed value; the existing empty and max messages stay first.
- Why not `.regex`: the same result. `.refine` keeps one message and does not change the error type for `min`.
- Module docs: add a section `## LF Login form` at the end of `docs/modules/auth/README.md` with `LF-BR1` (white space inside the identifier is refused in the form, with the text), `LF-BR2` (the form never sends before hydration: `method="post"` and a disabled submit until ready), and `LF-AC1` to `LF-AC4`. Add one line to `docs/modules/auth/ui.md` under the login screen with the field text and the disabled state. The employee README rows (BR42, BR43, BR57, BR58) stay as they are; the new rule cites them.
- Rate limit side effect: a space no longer reaches the API, so it no longer counts in the login rate limit. This is a gain, not a change of the limit.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | fe | FE | schema (shared) | `packages/shared/src/auth/auth.schema.ts`, `packages/shared/src/auth/auth.schema.test.ts`, `apps/web/src/test/auth/auth.schema.test.ts` | `frontend-forms` | `bun test packages/shared/src/auth/auth.schema.test.ts` (fails first) | – |
| T2 | fe | FE | component | `apps/web/src/components/ui/form/main.tsx`, `apps/web/src/features/auth/components/login-form.tsx`, `apps/web/src/test/auth/login-identifier.test.tsx`, `apps/web/src/test/auth/login-prehydration.test.tsx` | `frontend-forms`, `frontend-design`, `frontend-ui`, `frontend-testing` | `bun run --cwd apps/web test:ui src/test/auth/login-identifier.test.tsx src/test/auth/login-prehydration.test.tsx` (fails first) | T1 |
| T3 | fe | FE | docs | `docs/modules/auth/README.md`, `docs/modules/auth/ui.md` | `module-documentation` | `LF-BR1`, `LF-BR2`, `LF-AC1..4` exist and cite the tests | T2 |
| T4 | fe | FE | security evidence | `docs/reviews/2026-12-25-login-form-fixes-security.md` | `frontend-security-review` | file has `Scope:`, `Findings:`, `Remediation:`, `Re-review:`, `Status: PASS` | T2 |

Shared check before T2: `Form` is a shared ui component. Other callers keep working because `method` is optional.

## Execution Context

- Plan approved: option 1 (as planned), chosen by the worker on 2026-12-25 after the orchestrator answered that it stopped and told the worker to decide. The user did not approve this plan; the report names it.
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra, effort high (run by the orchestrator)
- Review cap: 5
- Finish: stop before push (the orchestrator pushes and opens the draft PR)
- Team mode: solo
- Positions: SA=all; ARC=all; BE=n/a; FE=all; QA=all

## Ledger

Format: `docs/ai-development-flow.md` §7.

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|
| RED | T1 | claude:claude-sonnet-5-5 | 6baa02e2 → 6baa02e2 | `bun test packages/shared/src/auth/auth.schema.test.ts` | 1 | LF-AC1 failed: `success` true for an identifier with a space |
| GREEN | T1 | claude:claude-sonnet-5-5 | 6baa02e2 → 37d001d3 | `bun test packages/shared/src/auth/auth.schema.test.ts` | 0 | 12 pass |
| RED | T2 | claude:claude-sonnet-5-5 | 6baa02e2 → 6baa02e2 | `bun run --cwd apps/web test:ui src/test/auth/login-identifier.test.tsx src/test/auth/login-prehydration.test.tsx` | 1 | 2 failed: form `method` null, submit not disabled |
| GREEN | T2 | claude:claude-sonnet-5-5 | 6baa02e2 → 37d001d3 | `bun run --cwd apps/web test:ui src/test/auth` | 0 | 74 pass |
| check | T1, T2 | claude:claude-sonnet-5-5 | 37d001d3 | `test:logic src/test/auth`, `typecheck:heap`, `check:conventions`, `check:arch`, `verify-greps --base f398ccbd` | 0 | 245 pass; no error; 22 pass; no hit |

## Record

Bug 1 (#133): the sign-in form sends a native GET before hydration, so the typed values go in the URL.
Root cause: `apps/web/src/features/auth/components/login-form.tsx:63` had no `method`, and the submit button was enabled in the server HTML (`:111`) — evidence: `login-prehydration.test.tsx` failed before (form `method` null, button not disabled).
Fix: `Form` takes `method`; `LoginForm` sets `method="post"` and disables the submit button until `useEffect` ran (`37d001d3`).
Test: `login-prehydration.test.tsx` (LF-AC3, LF-AC4) — failed before (2 of 3), passes after.

Bug 2 (#122): an identifier with white space inside passes the form and gets the generic 401 text.
Root cause: `packages/shared/src/auth/auth.schema.ts:7-12` had no white space rule — evidence: the LF-AC1 shared test failed before (`success` was true).
Fix: `.refine` after `.max(100)` with the message "Email, nomor karyawan, atau username tidak boleh berisi spasi" (`37d001d3`). Edge white space stays trimmed (BR57).
Test: `auth.schema.test.ts` LF-AC1 and LF-AC2 (shared), `login-identifier.test.tsx` LF-AC1 UI — LF-AC1 failed before, passes after.

Verification: CI only (user decision 2026-12-23, temporary deviation, re-confirmed 2026-12-24). Cheap targeted checks ran locally and passed: `bun test packages/shared/src/auth/auth.schema.test.ts`, `test:ui src/test/auth`, `test:logic src/test/auth`, `typecheck:heap`, `check:conventions`, `check:arch`, `verify-greps --base f398ccbd`. The full gates and `check:security` run in CI.

Security: none — checked: credential exposure in the URL (closed by this fix), CSRF and session code (unchanged), XSS (constant text), information leak (none). Evidence file: `docs/reviews/2026-12-25-login-form-fixes-security.md`.

Review: PENDING (the orchestrator runs the CODE review with cli codex gpt-6.2-astra).

Related risks: a script-less client that posts to `/login` on purpose gets a router error page; no value is in the URL. The user action of #133 (check the access logs, change a found password) stays open.

QA report: n/a — solo mode, a small form fix with unit and component tests.

Lessons: none — no incident: one environment step (`bun install --frozen-lockfile` for a missing node_modules) and no gate failure.
