# Google Sheets Mirror — Primitives and Rules

**Pattern (no HRIS implementation yet).** Checked against the code on 2026-12-21. HRIS has no
mirror and no Google client. The first mirror becomes the canonical example; add its Go folder, its
web folder, its queue, and its kill switch to this file.

## Primitives that exist

| Part | Path | Why |
|---|---|---|
| River job with a unique insert | `apps/api/internal/modules/activitylog/jobs.go` | `InsertOpts`, unique states, `river.JobCancel`, `RegisterJobs` |
| Enqueue with an audit row | `apps/api/internal/modules/activitylog/controller.go` (`clean`) | `db.InTx` + `InsertTx` + `LogTx`; `UniqueSkippedAsDuplicate` → 409 |
| Status from a job | `apps/api/internal/modules/activitylog/controller.go` (`cleanStatus`) | `JobGet`, kind check, `Output()`, state map |
| Job kinds and clients | `apps/api/internal/platform/jobs/jobs.go` | Kind constants, insert-only and worker clients |
| Worker wiring | `apps/api/cmd/worker/jobs.go` | `buildJobs` calls each `RegisterJobs` |
| Fake-able external IO | `apps/api/internal/platform/deps/deps.go` (`Storage`) | The model for a sheet client interface |
| BFF server function | `apps/web/src/features/me/signature/signature.functions.ts` | `createServerFn` + `bffCall` |

## Rules for new work

| Topic | Standard |
|---|---|
| Resync-all running check | Running = a job in `available`, `pending`, `scheduled`, `running`, or `retryable`. A unique insert enforces it |
| Per-record job | Unique by action and record id (J03). Add the slug to the args only when the id is not unique in the sheet |
| Failure writes | Put them in the service (A04); the worker calls the service |
| Worker error path | Catch and log; never drop an error silently |
| Row lookup | Slug only. No fallback to an editable code or a phone number |
| Status GET permission | The read key. The three POST routes use the write key |
| Contract schemas | A state enum with four values in the spec. No free string state |
| Failure `action` column | A database enum or a `CHECK`, not free text |
| Sheet client | An interface in `apps/api/internal/platform/<sheets>/` with a context timeout on every call (C04). Tests pass a fake |
| FE hooks | Query factory in `sheet.queries.ts` (FA06), `skipToken` (FD10), `useAction*` names (FD10). No `queryKey` in the hook, no `enabled` flag, no `useEffect` to reset polling |
| FE services | Return the generated type; a server function result goes through `unwrapBff` |
| FE drawer labels | Type the labels with the generated enum (FU07), not `Record<string, string>` |

## Choices that ADR 0031–0034 do not make

| Choice | Options | Where to decide |
|---|---|---|
| Google client library | The official Go client for Sheets, or direct REST calls. `google.golang.org/api` is not a dependency of `apps/api/go.mod` | The first `be` task |
| One-worker queue | Add a `sheet_sync` queue with `MaxWorkers: 1` in `apps/api/internal/platform/jobs/jobs.go` | The first `be` task |
| Progress store | A Redis key with a TTL, or a Postgres row | The first `be` task |
| Job insert point | `InsertTx` in the CRUD transaction (used here), or an insert after the commit | The plan |

One worker process runs today (`apps/api/cmd/worker`). A one-worker queue serializes only inside one
process: ask before you run a second worker process. Common drift rule:
`../../import-pipeline/references/cross-track-common.md` → Drift.
