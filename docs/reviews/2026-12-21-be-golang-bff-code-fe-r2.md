# CODE review: be-golang-bff, track fe, round 2

Reviewed commit: 1867c23 (delta `2627b61..1867c23`, 4 slices of at most 5 files)
Reviewer: codex:gpt-6-luna, effort medium, `codex exec -s read-only` in the detached worktree review-gobff
Previous round: `docs/reviews/2026-12-21-be-golang-bff-code-fe-r1.md`

| Slice | Verdict | Reply |
|---|---|---|
| r2a | REVISE | `/tmp/hris-gobff/code-fe-r2/r2a.out` |
| r2b | REVISE | `/tmp/hris-gobff/code-fe-r2/r2b.out` |
| r2c | REVISE | `/tmp/hris-gobff/code-fe-r2/r2c.out` |
| r2d | REVISE | `/tmp/hris-gobff/code-fe-r2/r2d.out` |

A1 (double casts) and A2 are confirmed fixed by the slices that hold them (r2a, r2b, r2c, r2d summaries). The
round-1 coverage gap of `use.command-outcome.test.tsx` is closed (r2d: no defect).

Verdict of the round: REVISE (one medium finding accepted).

## Dispositions

- r2b/F1 (medium, FT03): ACCEPT. `apps/web/src/features/me/me.service.ts:22` casts `postFile(...)`, which returns
  `Json` (`apps/web/src/features/me/file-upload.ts:14`), to `ResponsePhotoDTO`. Fix: type `postFile` per file route
  from the contract operation that the route forwards to, so the service needs no cast.
- r2c/F1 (low, FT01): ACCEPT, fixed in the same batch. `apps/web/src/test/me/address.service.test.ts:30` passes a
  partial body `as never`; type it from the update request instead.
- r2a/F1 (medium): REJECT. `Wire` maps a contract `unknown` field to `Json`. The value crosses HTTP as JSON, so it
  can only be `Json`; a `Date` cannot be on the wire (openapi-typescript emits `string` for `format: date-time`).
- r2a/F2 (medium): REJECT. `packages/contract/src/api.gen.ts` has no `any` (search for `: any`, `<any>`, ` any;`:
  0 hits); the case cannot occur.
- r2b/F2 (medium): REJECT. The date check asks for runtime validation of the API answer, which the user excluded
  (Zod only for forms, plan line 356). The contract declares `format: date-time`; the Go API writes it.
- r2d/F1 (medium): REJECT for this track. The Zod response parsing of the rbac services is older than this branch
  (`apps/web/src/features/rbac/rbac-response.ts` exists at f85de40). The user's decision sets the source of the wire
  types; removing older parsing is a refactor outside T17–T21. Follow-up for T23 (shared cleanup).
