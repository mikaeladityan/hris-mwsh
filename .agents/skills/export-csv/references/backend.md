# Export CSV — Backend (Go)

**Pattern (no HRIS implementation yet).** Rules: S01, S02, S06, S15, S18, H05, D09, C05, A04.
Integration notes: `docs/modules/table-reports.md` (check it against the spec first). The examples
use an `employee` module as a pattern.

A synchronous export runs in the request: count, read, render, return a file. A large or slow
export that must run in the background is a River job (`backend-jobs`).

Shared parts (route, `reportRows`, print handler, tests): `table-report-core.md`.

## CSV handler

```go
func (h *handler) reportCSV(w http.ResponseWriter, r *http.Request) error {
    req, err := decodeReportRequest(r)             // the spec validator accepted the shape already
    if err != nil { return err }
    data, err := h.svc.reportCSV(r.Context(), req)
    if err != nil { return err }
    h.svc.logActivity(r.Context(), activity.Create, fmt.Sprintf("Report karyawan: csv, scope=%s, columns=%d", req.Scope, len(req.Columns)))
    w.Header().Set("Content-Type", "text/csv; charset=utf-8")
    w.Header().Set("Content-Disposition", `attachment; filename="laporan-karyawan.csv"`)
    w.WriteHeader(http.StatusOK)
    _, err = w.Write(data)
    return err
}
```

- Status 200, `Content-Type: text/csv; charset=utf-8`, and `Content-Disposition: attachment` (H05).
- Log metadata only, never row data.
- `httpx.WriteSuccess` writes the JSON envelope. A file response writes its own headers. A shared
  `WriteCSV` helper in `apps/api/internal/platform/httpx/` is the place for it once a second export needs it.

## Service: CSV writer

```go
const utf8BOM = "\xEF\xBB\xBF"

func (s *service) reportCSV(ctx context.Context, req reportRequest) ([]byte, error) {
    report, err := s.reportRows(ctx, req)
    if err != nil { return nil, err }
    var buf bytes.Buffer
    buf.WriteString(utf8BOM)
    w := csv.NewWriter(&buf)
    w.UseCRLF = true
    // header row from report.Columns, then one record per row with escapeCell(cell)
    w.Flush()
    return buf.Bytes(), w.Error()
}
```

- `encoding/csv` quotes a field that holds a comma, a quote, or a line break (RFC 4180).
- `escapeCell` prefixes `'` to a **text** cell that starts with `=`, `+`, `-`, `@`, tab, or CR. A number
  stays a number, so a negative amount is not escaped.
- Round-trip escaping: when the file must re-import a text cell that starts with `=`, `+`, `-`, or
  `@`, use a reversible marker with an encode and a decode function next to the import header list.
  The plain `'` prefix does not round-trip.
- Use one writer. Do not copy an escape function into a second module. Shared code goes to
  `apps/api/internal/platform/` (A08); a module never imports another module.
- Write the BOM as the byte escape `\xEF\xBB\xBF`. Agent edit tools normalize a raw U+FEFF (L187).

## Header round trip (critical)

An exported file must re-import without renamed columns. Export headers are **case-exact and
space-exact** copies of the import header list.

```go
// Single source for the import and the export of the module.
var importHeaders = []string{"SLUG", "CODE", "NAME" /* ... */}
// Display-only columns: in the export, not in the import.
var exportDisplayHeaders = []string{"UPDATED BY", "CREATED AT", "UPDATED AT"}
```

1. Every import header appears in the export with the same spelling.
2. Name display-only columns (not in the import) in the module `api.md`.
3. Numbers export as raw numbers (`60`, not `"60 hari"`).
4. Enums export as tokens (`PERMANENT`, `CONTRACT`), never translated labels.
5. Dates export as ISO 8601 strings.

## Limits

Shared limits (rows, selected ids, body): `table-report-core.md` → Contract. Use one Go constant
for the row cap. Do not add a module constant.

## Rate limit (S15)

S15 asks for a rate limit on export endpoints. Put a limiter on every new report route.
`middleware.RateLimit(options)` in `apps/api/internal/platform/httpx/middleware/limits.go` builds one
(Redis-backed; `GlobalRateLimitOptions` shows the options). One limiter can cover the CSV and print
routes of one module. A report route without its own limiter has only the global limiter of
`apps/api/internal/app/app.go`. Record that gap in the plan when you touch one.
