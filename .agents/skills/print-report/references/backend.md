# Print and Report — Backend

No HRIS module has a print endpoint yet. The first table report and the first document print
become the canonical examples (`implementations.md`). Use the templates in this file and in
`../../export-csv/references/table-report-core.md`.

Shared parts (contract, route, controller, `reportRows`, tests): `../../export-csv/references/table-report-core.md`.

## Document print data

Use a separate endpoint only when the print needs data that the detail DTO does not hold, or a
separate permission.

```ts
documentRoute.get("/:slug/print-data",
    requirePerm(PERMISSIONS.<module>.read),
    requirePerm(PERMISSIONS.<module>.print),
    validate("param", Param<Document>Schema),
    printDataHandler,
);
```

- The service applies the same owner and scope checks as the detail read (S05).
- The DTO holds server values for names, approvers, times, and the status (S10). The frontend
  never builds a signature name from client state.
- A print-data GET changes no data, so it writes no activity log. A print that needs only the
  detail DTO reads that DTO and needs no endpoint.

## Tests

Table report tests: `../../export-csv/references/tests.md`.
