# Print and Report — Backend (Go)

**Pattern (no HRIS implementation yet).** No HRIS module has a print endpoint. The first table
report and the first document print become the canonical examples (`implementations.md`). Use the
templates in this file and in `../../export-csv/references/table-report-core.md`.

Shared parts (contract, route, handler, `reportRows`, tests): `../../export-csv/references/table-report-core.md`.

## Document print data

Use a separate endpoint only when the print needs data that the detail response does not hold, or
a separate permission.

```go
route("GET /api/app/<module>/{slug}/print-data", h.printData,
    middleware.RequirePerm(rbac.<Module>Read),
    middleware.RequirePerm(rbac.<Module>Print),
)
```

- Take the key constants from package `rbac`, the generated `apps/api/internal/platform/rbac/permissions_gen.go`
  (example: `rbac.UserRead`). `RequirePerm` is in `apps/api/internal/platform/httpx/middleware/perm.go`.
  Chain two of them for the two keys.
- The service applies the same owner and scope checks as the detail read (S05).
- The response holds server values for names, approvers, times, and the status (S10). The frontend
  never builds a signature name from client state.
- A print-data GET changes no data, so it writes no activity log. A print that needs only the
  detail response reads it and needs no endpoint.
- Return the success envelope with `httpx.WriteSuccess(w, http.StatusOK, data)` (H05).

## Tests

Table report tests: `../../export-csv/references/tests.md`. A print-data test checks 401, 403 for each
of the two keys, a foreign owner → 404, and the server-built names.
