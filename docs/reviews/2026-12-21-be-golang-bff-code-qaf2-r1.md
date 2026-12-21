# CODE review r1 — be-golang-bff QA-F2 (response validator)

- Reviewer: `codex:gpt-6-luna`, effort medium, `cli` read-only, review worktree detached at `679e873`
- Delta: `4a0d618..679e873` (merge of `refactor/be-golang-bff-fix-respval`), generated files left out
- Raw outputs: `/tmp/hris-gobff/review-r3/{go,spec}.out`

| Part | Input | Verdict |
|---|---|---|
| Go: `httpx/respcheck`, `dbtest.ValidateResponses`, test env wiring, parity fixtures | `apps/api` diff without `api.gen.go`, 368 lines | REVISE (1 medium) |
| Contract: added statuses, shared responses, `const: success` | `packages/contract/openapi` diff, 166 lines | REVISE (1 medium) |

## Findings and dispositions

| Finding | Severity | Path | Disposition | Evidence or fix |
|---|---|---|---|---|
| go-F1 | medium | `apps/api/internal/platform/httpx/respcheck/respcheck.go:64` | rejected | A flush carries no bytes. Every byte goes through `captureWriter.Write`, which copies it to the buffer before it forwards it (`respcheck.go:76-79`). The embedded `http.ResponseWriter` promotes only `Header`, `Write`, and `WriteHeader`, so `io.Copy` also uses `Write`. No production code calls `Flush`, `Hijack`, or `http.ResponseController` (`rg` in `apps/api/internal`, generated files left out: no match) |
| spec-F1 | medium | `packages/contract/openapi/components/responses.yaml:51` | accepted | A sanitizer refusal answers `INVALID_INPUT` (`middleware/sanitizer.go:17`), not `HTTP_EXCEPTION`. The orchestrator found the same error in `UnsupportedMediaType`: the code is `UNSUPPORTED_MEDIA_TYPE` (`sanitizer.go:40`). Fix dispatch `ctx_e92f4269871e` |

## Round 2

- Fix: `499c806` (merge `a234519`). `BadRequest` names `HTTP_EXCEPTION` for a malformed JSON body and `INVALID_INPUT` for a sanitizer refusal. `UnsupportedMediaType` names `UNSUPPORTED_MEDIA_TYPE`. `InternalError` and `BadGateway` were already right.
- Review: delta `679e873..a234519`, contract part, 22 lines, review worktree at `a234519`. Verdict: APPROVED, no finding (`/tmp/hris-gobff/review-r3/r2.out`).

Loop closed: APPROVED. No high or medium finding stays open.
