# CODE review: be-golang-bff, track fe, round 1

Reviewed commit: 2627b61 (diff `f85de40..2627b61 -- apps/web`, 18 slices)
Reviewer: codex:gpt-6-luna, effort medium, `codex exec -s read-only` in the detached worktree review-gobff
Builder: claude:sonnet (orca workers). Orchestrator: claude:opus-5-5

## Attempts

- Attempt 1 (full prompt): 13 of 18 slices BLOCKED (the reviewer stopped before it read the slice files; L557).
- Attempt 2 (short prompt with the facts inline): 12 slices again; 4 stayed BLOCKED.
- Attempt 3: those 4 slices split into halves of 5 files; 2 halves BLOCKED (one read the 150-line rule as a stop, one had a read denial).
- Attempt 4: the 2 halves with a clarified chunk rule. Every slice now has a verdict.

| Slice | Verdict | Reply |
|---|---|---|
| s02 | APPROVED | `/tmp/hris-gobff/code-fe-r1/s02.out` |
| s05 | REVISE | `/tmp/hris-gobff/code-fe-r1/s05.out` |
| s07 | REVISE | `/tmp/hris-gobff/code-fe-r1/s07.out` |
| s10 | APPROVED | `/tmp/hris-gobff/code-fe-r1/s10.out` |
| s11 | APPROVED | `/tmp/hris-gobff/code-fe-r1/s11.out` |
| s18 | APPROVED | `/tmp/hris-gobff/code-fe-r1/s18.out` |
| s01 | REVISE | `s01.v2.out` |
| s03 | REVISE | `s03.v2.out` |
| s04 | REVISE | `s04.v2.out` |
| s06 | REVISE | `s06.v2.out` |
| s09 | REVISE | `s09.v2.out` |
| s13 | REVISE | `s13.v2.out` |
| s14 | APPROVED | `s14.v2.out` |
| s15 | APPROVED | `s15.v2.out` |
| s08a | REVISE | `s08a.v3.out` |
| s12b | APPROVED | `s12b.v3.out` |
| s16a | APPROVED | `s16a.v3.out` |
| s16b | APPROVED | `s16b.v3.out` |
| s17a | REVISE | `s17a.v3.out` |
| s17b | APPROVED | `s17b.v3.out` |
| s08b | REVISE | `s08b.v4.out` |
| s12a | REVISE | `s12a.v4.out` |

Verdict of the round: REVISE (medium findings open).

## Findings and dispositions

Finding IDs are `<slice>/F<n>` of the slice replies listed above. The full reply text stays in the reply files.

### A1 — unsafe casts in the services and server-function results (accepted, medium)

Findings: s05/F1, s07/F1, s03/F1, s06/F1–F6, s09/F1–F3, s08a/F1, s08a/F2, s08a/F3–F6 (low).

Evidence (orchestrator check at 2627b61): 16 `as unknown as <DTO>` casts in seven service files, for example
`apps/web/src/features/me/me.service.ts:12`, `apps/web/src/features/activity-log/activity-log.service.ts:28`,
none with a `// reason:` comment. Input casts `as never` hide the contract type of query and body, for example
`activity-log.service.ts:28` (`toQuery(q) as never`) and `features/user/user.service.ts:60`. Rule: FT01
(`as unknown as X` needs a `// reason: ...` comment), FT03, FT09; BR10 (the contract is the one source).

Disposition: ACCEPT the typing part. Type the BFF result from the contract (the success data type of
`paths[P][M]`), so each server function returns `BffResult<data of the operation>` and each service returns
`unwrapBff(...)` without a cast. Remove each `as never` on an input: send the contract request type, with a
typed mapper where the shared form DTO and the contract type differ. If the TanStack Start serializable type
forces one cast, keep exactly one, in the shared helper, with a `// reason:` comment.

REJECT the runtime-parse part ("validate each response with a schema"). The user decided in discovery round 1
that Zod stays only for forms and the wire types come from `openapi-typescript` (plan, Clarifications, line 356). The
code before the change (`apiFetch<T>`) did not parse responses either.

### A2 — a stale 401 clears the client session of a newer sign-in (accepted, medium)

Finding: s04/F1. Evidence: `apps/web/src/features/auth/auth.shell.ts:47-49` sets `clearSessionAtom` for every
401, while a success answer is applied only through the request ticket (`:38`, `:45`). Scenario: `/me` starts for
session A, the user signs in as B, the late 401 of A clears the store of B.
Disposition: ACCEPT. Apply the 401 only when the ticket of the request is still the current one (the same check
that `applyMeAnswerAtom` uses). Test first: a late 401 with an old ticket keeps the newer session.

### Rejected

- s01/F1 (undefined input throws in `apiInput`): `apps/web/src/lib/bff-input.ts:15` reads `data?.params`,
  `data?.query`, and `data?.body`; every read is optional. No TypeError path.
- s13/F1: not a defect. The reviewer reports that it did not read `use.command-outcome.test.tsx` past line 150.
  Round 2 names that file again.
- s17a/F1 (hook tests mock the services): the repo pattern tests hooks with a mocked service module
  (`frontend-testing`). The services have their own tests: `apps/web/src/test/rbac/account.service.test.ts`,
  `division.service.test.ts`, `position.service.test.ts`, `role.service.test.ts`, `permission.service.test.ts`.
- s08b/F1 (act-as-grant service changed without a test): `apps/web/src/test/user/act-as-grant/act-as-grant.service.test.ts:25-43`
  mocks `actAsGrantGetFn`, `actAsGrantSaveFn`, and `actAsGrantRevokeFn` and asserts the exact calls. The slice
  diff did not hold the test file.
- s12a/F1 (two tests with the same input): the inputs differ. `apps/web/src/test/auth/auth-session.server.test.ts:273`
  throws `401 "Invalid credentials"` (inactive); `:284` throws `401 "Unauthorized"` (anonymous).

### Accepted risk (low)

- s01/F2 (two concurrent rotations of one session ID): rotation happens only at act-as start, resume, and end, and
  at an act-as 401, each a single user action. The orphan Redis key expires with its TTL, and sign-out revokes the
  refresh family at the API (X5), which also ends the orphan's tokens. Severity lowered to low; no fix.

## Candidate lessons

- Codex at effort medium stopped before it read the slice files when the prompt asked it to read AGENTS.md, the
  plan, and the checklists first (13 of 18 BLOCKED). A short prompt with the facts inline, slices of 5 files,
  and an explicit chunk rule ("run as many commands as a file needs") gave a verdict for every slice.
