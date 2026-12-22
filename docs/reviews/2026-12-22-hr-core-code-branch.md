# CODE review — hr-core whole branch (O7)

- Branch: `feature/hr-core`, base `080dcd8` (staging)
- Reviewed commits: `5749f80` (round 1), `bdd052a` (round 2 and the confirmation)
- Reviewer: Codex CLI, model gpt-6-luna, effort medium, `codex exec -s read-only` in a detached checkout; `git status` was empty after each run
- Author: Claude Code (claude:sonnet workers; claude:claude-opus-5-5 orchestrator for the records)
- Scope: what the track reviews did not cover. The fe, be (employee), and be-organization tracks have their own records (`2026-12-22-hr-core-code-fe.md`, `2026-12-22-hr-core-code-be.md`, `2026-12-22-hr-core-code-be-organization.md`)
- Round verdict: APPROVED (no open high or medium finding)

## Slices

| Slice | Content | Round | Verdict |
| --- | --- | --- | --- |
| w1a | Route rename `179e6c0` (base `ddfb06c`), production: web routes, links, guards, sidebar, `CHANGE_PASSWORD_PATH`, Go notification links | 1 | APPROVED |
| w1b | Route rename `179e6c0`, tests | 1 | APPROVED |
| w2 | Cross-cutting changes in one excerpt (721 lines) | 1 | BLOCKED: excerpt too large; split into w2a and w2b |
| w2a | `AGENTS.md`, lock namespace registry, S01 exception in `rules.md`, `scripts/check-security-quality.ts` and its test | 1 | REVISE (w2a-F1) |
| w2a | Confirmation of the w2a-F1 rejection | 2 | APPROVED |
| w2b | App wiring, worker job registration, `config.go`, migration `00010` | 1 | APPROVED |
| w3a | Records `44179b3`, `5749f80`: `docs/modules/employee` | 1 | REVISE (w3a-F1) |
| w3b | Records: `docs/modules/organization`, `settings`, modules index, PRD | 1 | REVISE (w3b-F1, w3b-F2) |
| w3c | Delta `5749f80..bdd052a` (fixes of w3b) | 2 | APPROVED |
| w4 | Delta `b76034a..9a7b72e`: CI fix of the expected Go module list | 3 | APPROVED |

## Dispositions

| Finding | Severity | Disposition | Evidence |
| --- | --- | --- | --- |
| w2a-F1 | medium | Rejected; the reviewer confirmed in round 2 | The organization lookup exception file pattern `[^/]*routes\.go` equals the scanned route file set (`check-security-quality.ts:141`). The exception binds to the path prefix `/api/app/organization/lookups/`, so a route under another path still needs `RequirePerm` |
| w3a-F1 | medium | Rejected | The reviewer marked it unverified. `employee/routes.go:23` and `jobs.go:86` pass `Config.BusinessTimeZone` to the service; `employee/flow.md` states this zone for list, detail, edit, form-config, and the daily jobs, and the first location zone for create |
| w3b-F1 | medium | Accepted, fixed in `bdd052a` | `organization/ui.md` named `/api/app/organization/organization/contracts/expiring`; the OpenAPI path is `/api/app/organization/contracts/expiring` |
| w3b-F2 | medium | Accepted, fixed in `bdd052a` | The protected position rule was on the divisions lookup row (`api.md`) and named the wrong query (`data.md`). The positions lookup uses `LookupPositionRoles` and leaves out a position whose every Role is protected (`lookup_division_position.go:38–70`) |

## Raw output

`/tmp/hr-core/branch-*.out` (not kept in the repo).
