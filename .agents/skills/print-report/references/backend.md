# Print and Report — Backend

Canonical implementation: `apps/api/src/modules/application/suppliers/` (`supplier.route.ts`,
`supplier.controller.ts`, `supplier.service.ts` → `reportRows`). It is the smallest dataset that
uses every part of the contract. Document print data: no module has an example now (the QC handover held it and was removed 2026-12-14); the template is below.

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
- A print-data GET changes no data, so it writes no activity log. The PO print reads the detail
  DTO it already has and needs no endpoint.

## Tests

Table report tests: `../../export-csv/references/tests.md`.
