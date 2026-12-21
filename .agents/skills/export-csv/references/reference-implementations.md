# Export CSV — Primitives and Target Design

**Pattern (no HRIS implementation yet).** Checked 2026-12-21. No HRIS module has the typed report
endpoints. The first module that adds a report becomes the reference. Record it here.

## Primitives that exist

| Part | Path | Why |
|---|---|---|
| FE report action hook | `apps/web/src/hooks/use-table-report-actions.ts` (`useActionTableReport`) | Busy guard, error toast, CSV and print |
| FE selection | `apps/web/src/hooks/use-table-report-selection.ts`, `apps/web/src/lib/table-report-selection.ts` | Row selection with a context fingerprint |
| FE buttons | `apps/web/src/components/ui/table/report-actions.tsx` (`GenericReportActions`) | One button block |
| FE download | `apps/web/src/lib/utils/table-report.ts` (`downloadTableReportCsv`) | One anchor download path |
| Body limit, rate limit | `apps/api/internal/platform/httpx/middleware/limits.go` (`BodyLimit`, `RateLimit`) | S06 and S15 for report routes |
| Success envelope | `apps/api/internal/platform/httpx/response.go` (`WriteSuccess`) | Print JSON answer |
| Activity log | `apps/api/internal/platform/activity/` | S02 and S18 |
| BFF call | `apps/web/src/lib/api.server.ts`, `apps/web/src/lib/session-context.server.ts` (`bffCall`) | The only way to reach the Go API |

No Go report primitive exists: the cap, the membership check, the CSV writer, and the cell escape
are new code. Put each in the first module, then move it to `apps/api/internal/platform/` when a
second dataset needs it.

## Target design of a new report

A new report service is read-only with `RepeatableRead`, checks the cap and the membership,
escapes cells, writes BOM and CRLF, logs the activity, and sets a `BodyLimit`. It uses set-based
statements for selected ids, not goroutines over id chunks (L392). A dataset with a dedicated
export key gates CSV with `*:export` and print with the read key, with one `<Can>` block per key.

## Rules for new work

1. **No legacy paths.** New code uses `POST /report/csv`, never a `GET /export`.
2. **One cap constant.** One Go constant for the row cap; the spec holds the same number.
3. **Escaping marker.** A plain report writer prefixes `'`. A dataset that the import reads back
   needs a reversible marker; design it with the import.
4. **One CSV writer.** Do not add a module `escape` function.
5. **Permission style.** Permission keys come from the generated `permissions_gen.go`, not from strings.
6. **Rate limit (S15).** A report route that reads a large dataset adds a rate limiter.
7. **Filenames.** Indonesian kebab-case file names and `downloadTableReportCsv`, not an inline anchor.
8. **Client helper.** `components/ui/table/export.ts` → `exportToCSV` has no formula escaping
   and writes LF line ends. Do not use it for a dataset (`references/frontend.md`).

## Choices that ADR 0031–0034 do not make

| Choice | Options | Where to decide |
|---|---|---|
| How the BFF returns a CSV body | A raw-response method on `api.server.ts`, or a dedicated server route that calls the Go API itself | The first `fe` task |
| Read-only `RepeatableRead` transaction | A `platform/db` helper with options, or `pool.BeginTx` in the service | The first `be` task |
| Where the CSV writer lives | The first module, then `apps/api/internal/platform/` | The first `be` task |

No XLSX export exists. Common drift rule: `../../import-pipeline/references/cross-track-common.md` → Drift.
