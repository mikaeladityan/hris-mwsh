# DESIGN review r1 — be-golang-bff

Reviewed SHA: a9f7eec · Reviewer: Codex CLI 0.179.0, gpt-6-luna, effort medium, `-s read-only` · Author: Claude Code (opus)

Verdict: REVISE  
Summary: [Certain] ADR 0031–0034 cover most stated migration and security requirements. ADR 0033 omits a required session revocation guarantee, and its CSRF coverage does not clearly satisfy BR5 for all state-changing BFF calls.

Findings:
- id: F1
  severity: high
  rule: BR8, AC9
  path: docs/architecture/0033-bff-session.md:7
  evidence: The design puts tokens and act-as state in Redis, then says logout deletes the BFF key. It does not specify how the Go API durably revokes the underlying session. BR8 requires revocation to end the session, and AC9 requires a copied cookie to stop working after logout. Existing ADR 0010 and `apps/api/src/lib/paseto.ts` define durable revocation; deleting the BFF key alone does not revoke a token already held or copied elsewhere.
  fix: Specify the Go API logout and durable revocation behavior, including how session revocation invalidates access and refresh tokens, and how the BFF handles API logout failure.

- id: F2
  severity: medium
  rule: BR5, X1
  path: docs/architecture/0033-bff-session.md:4
  evidence: Item 4 says `createCsrfMiddleware()` runs on every server function and server route, but item 1 routes feature calls through server functions and item 10 defines file actions as server routes. The design does not state how it covers other state-changing server functions or routes. BR5 requires every state-changing BFF call to pass CSRF checks; AC6 tests a direct server function call.
  fix: Define CSRF coverage as applying to every state-changing BFF endpoint, including direct server-function URL calls and file routes, and specify the middleware registration mechanism for each endpoint type.

Coverage: Read AGENTS.md, CLAUDE.md, docs/product-context.md, flow §6.2, docs/team.md, ADRs 0001, 0003, 0005, 0007, 0010, 0011, 0012, 0022, ADRs 0031–0034, their README rows, and the plan Discovery section. Checked the stated Go/API, contract, session, job, and parity decisions against requirements BR1–BR16 and AC1–AC19.  
Limitations: The requested current source paths were not inspected in this review. Claims about current implementation behavior are limited to evidence quoted in the plan and ADRs.

## Dispositions

- F1 (high): accepted. ADR 0033 item 7 now states the logout order: API logout revokes the refresh family
  under the account session lock (`apps/api/src/modules/auth/auth.service.ts:316-327`); ADR 0010 makes each
  access token of a dead family answer 401; the BFF deletes the key and clears the cookie also when the API
  call fails, and logs a warning without a token. ADR 0031 item 7 names refresh rotation, reuse detection,
  and family logout as kept behavior.
- F2 (medium): accepted. ADR 0033 item 4 now adds `src/start.ts` with `createCsrfMiddleware()` in
  `requestMiddleware`, which covers every server function URL (direct calls included) and every server
  route, files included; state-changing server functions use POST.
