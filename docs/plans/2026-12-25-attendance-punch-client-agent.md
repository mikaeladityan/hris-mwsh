# Plan: attendance punch reads the client user agent

Date: 2026-12-25 · Branch: `bugfix/attendance-punch-client-agent` (flow §2.0) · Tier: Bug · Job: bugfix
Modules: [attendance](../modules/attendance/README.md)

## Brief

- Goal: a punch stores the browser user agent that the BFF forwards, not the HTTP client agent `node` (issue #131).
- Expected result: a punch from a phone has no NON_MOBILE_AGENT flag and stores the phone agent (AC51, AC78).
- Non-goals: the flag rules, the Settings values, the BFF code, the contract, PR #129 screens.

## Design

- Symptom: every punch through the BFF gets the flag NON_MOBILE_AGENT. FLAG asks a note at each punch. REFUSE blocks all punches.
- Expected result source: AC51 and AC78 of the attendance module docs; `devicesession.DeviceFrom` (OI3) for the trust rule.
- Root cause: `apps/api/internal/modules/attendance/punch_handler.go:64` reads `r.UserAgent()`. The caller is the BFF, so the value is `node`.
  The BFF already sends the browser agent in `X-Client-User-Agent` (`apps/web/src/lib/api.server.ts:125`, `session-context.server.ts:125`).
- Not a BFF bug: `callAsSession` forwards `clientUserAgent` for the punch route (`session-call.server.ts:45`).
- Why the test passes today: `punch_helpers_test.go:199` sets only `User-Agent`, never the BFF header.
- Fix: the handler takes the agent from `devicesession.DeviceFrom(r).UserAgent`. It trims, falls back to `User-Agent`, and cuts at 500 characters.
  The local `cutRunes` has no other user, so it goes away. `userAgentMaxChars` stays if the service uses it.
- Test: the helper `send` sends `agent` in `X-Client-User-Agent` and sets `User-Agent: node`, as the BFF does. Every punch test then runs the real path.
  A new test checks the stored agent and the missing flag.
- Tier check: no contract change, no new endpoint, no auth change, no migration, one module. Bug tier holds.
- Overlap: PR #129 edits `apps/web/src/features/attendance/`. This plan changes no file there.

## Tasks

| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |
|---|---|---|---|---|---|---|---|
| T1 | be | BE | handler, test | `apps/api/internal/modules/attendance/punch_handler.go`, `apps/api/internal/modules/attendance/punch_helpers_test.go`, `apps/api/internal/modules/attendance/punch_test.go` | `backend-endpoint`, `backend-testing` | `go test -race -count=1 -run 'AC51\|ClientAgent' ./internal/modules/attendance/` (fails first; CI only) | – |

## Execution Context

- Plan approved: user, 2026-12-25 (Plan stop), option 1
- Execution mode: 1 (after the Plan stop; flow §5)
- Transport: inline
- Main executor: claude:claude-sonnet-5-5 (user answer 2026-12-24)
- Code reviewer: cli codex gpt-6.2-astra, effort high, run by the orchestrator
- Doc reviewer: cli codex gpt-6.2-astra, effort high, run by the orchestrator
- Review cap: 5
- Finish: stop before push (the orchestrator pushes and opens the draft PR)
- Team mode: solo
- Positions: SA=all; ARC=all; BE=all; FE=n/a; QA=all

## Ledger

| Stage | Task | Agent:model | Commit in → out | Command | Exit | Evidence |
|---|---|---|---|---|---|---|

## Record

Bug: a punch through the BFF stores the user agent `node` and gets NON_MOBILE_AGENT (issue #131).
Root cause: `punch_handler.go` read `r.UserAgent()`, the BFF's own header — evidence: `punch_handler.go:64`; `punch_helpers_test.go` sent only `User-Agent`.
Fix: the handler reads `devicesession.DeviceFrom(r).UserAgent`; the unused `cutRunes` and `userAgentMaxChars` are removed.
Test: `TestPunchStoresClientAgentAC51`, and the helper now sends `X-Client-User-Agent` with `User-Agent: node` for every punch test. RED: CI only (needs Postgres); the test compiles (`go vet`).
Verification: CI only (user decision 2026-12-23, temporary deviation). Run locally: `go build ./...` (0), `go vet ./internal/modules/attendance/` (0), `gofmt -l` (no output), `golangci-lint run ./internal/modules/attendance/...` (0 issues).
Security (fast check, flow §2.1): none — checked: the header trust rule equals `devicesession.DeviceFrom` (only the BFF passes the credential middleware, so a browser cannot forge it); the value is trimmed and cut at 500 characters; no new route, input field, SQL, or permission; the stored value stays evidence, not an authorization input.
Review: PENDING (orchestrator runs the code review).
Related risks: none found; `DeviceFrom` stores `unknown` for an empty agent, which still sets NON_MOBILE_AGENT as before.

QA report: n/a — bug fix; QA finding Q1 of PR #129 is the source.

Lessons: none — a test helper that skipped the BFF header was a one-step gap; QA finding Q1 is the evidence in the issue
