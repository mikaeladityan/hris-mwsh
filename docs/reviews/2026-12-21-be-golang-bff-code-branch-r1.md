# CODE review — refactor/be-golang-bff, whole branch, round 1

- Reviewer: codex:gpt-6-luna, effort medium, `codex exec -s read-only` in the detached review worktree `review-gobff` at `c08faf3`.
- Scope: the integration seam after the O7 merge of the `be` and `fe` tracks. Each track had passed its own CODE review (fe r3, be r1) and security review. Four slices of five files: b1 BFF request and error envelope, b2 sign-in, refresh, and logout, b3 uploads, b4 CI and task wiring.
- Raw replies: `/tmp/hris-gobff/code-branch-r1/bN.out`.

## Verdict

REVISE. b1 APPROVED; b2, b3, b4 REVISE. One finding is accepted (b4 F1); the other three are rejected with evidence.

## Findings and dispositions

### b1 (APPROVED)

No finding. The reviewer confirmed the credential and client IP headers, the timeout order, and the error envelope for 413, 429, 503, and 504.

### b2 (REVISE) — F1, medium: the API refresh handler sets the refresh cookie on its answer to the BFF

Disposition: REJECTED. The BFF does not forward any API response header to the browser. `apps/web/src/lib/api.server.ts:107-127` builds its own request headers and returns only the parsed `data` of the JSON body; no response header leaves `createApiClient`. The O7 visual check read the browser cookies after sign-in: the only HRIS cookie was `__Host-hris_session` (HttpOnly, Secure, 64 characters); no `REFRESH-TOKEN` cookie. The API cookie keeps TS parity for a direct client; a cleanup is a T23 candidate, not a defect.

### b3 (REVISE) — F1, medium: the BFF refuses a second `file` field, the API takes the first

Disposition: REJECTED. The reviewer states that the BFF rebuilds the form with one file, so nothing extra reaches the API. A stricter BFF than API is not a mismatch that fails a valid upload.

### b3 (REVISE) — F2, medium: the BFF checks `file.type`, the API checks the part Content-Type

Disposition: REJECTED. The BFF sends the part with `file.type` as its Content-Type (`apps/web/src/features/me/file-route.server.ts:73-77`: `forward.append("file", file)`), and both allowlists name the same three types (`file-route.server.ts:21`, `apps/api/internal/modules/me/image.go:18-20`). The API also checks the real bytes (S2 checklist, `http.DetectContentType`). The reviewer named no input that passes the BFF and fails the API.

### b4 (REVISE) — F1, medium: the web tasks build the Go API through a stale dependency

Disposition: ACCEPTED. `apps/web/package.json:26` still lists `"@hris/api": "workspace:*"`; `rg` finds no import of it in `apps/web`. With `turbo.json` `^build`, each turbo `gate`, `typecheck`, `test`, or `build` of `@hris/web` schedules `@hris/api#build` (a Go build). CI still passes (the `sop-gate` job installs Go; `frontend-ui` calls vitest without turbo), so the effect is a needless Go toolchain need and build time for web work. Fix dispatched to FE: remove the dependency line and its lockfile entry.

## Accepted risks (low)

None.
