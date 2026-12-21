# Template — OpenAPI table report contract

**Pattern (no HRIS implementation yet).** Add to `packages/contract/openapi/paths/<module>.yaml`
(operations) and `packages/contract/openapi/components/` (schemas). ADR 0032 owns the layout. Read the
existing files first and match their style. Replace `<X>`, the column keys, and the query fields.
Run `bun run --cwd packages/contract gate` and commit the generated files with the spec.

```yaml
# components: shared by every dataset
ReportScope:
  type: string
  enum: [ALL, SELECTED]
ResponseTableReport:
  type: object
  required: [title, columns, rows, total]
  properties:
    title: { type: string }
    columns:
      type: array
      items:
        type: object
        required: [key, label]
        properties: { key: { type: string }, label: { type: string } }
    rows:
      type: array
      maxItems: 50000
      items:
        type: object   # keys equal column keys; cells are string, number, boolean, or null
        additionalProperties: { type: [string, number, boolean, "null"] }
    total: { type: integer, minimum: 0 }   # equals rows.length

# components: one set per dataset
EmployeeReportColumn:
  type: string
  enum: [slug, code, name, updated_at]   # same keys as the export columns, in display order
EmployeeReportQuery:
  type: object
  additionalProperties: false           # filter and sort only: no page, take, or visibleColumns
  properties:
    search: { type: string, maxLength: 100 }
    sortBy: { type: string, enum: [name, code, updated_at] }   # a whitelist
    sortOrder: { type: string, enum: [asc, desc] }
RequestEmployeeReport:
  oneOf:
    - type: object
      required: [scope, query]
      additionalProperties: false
      properties:
        scope: { const: ALL }
        query: { $ref: "#/components/schemas/EmployeeReportQuery" }
        columns: { type: array, uniqueItems: true, items: { $ref: "#/components/schemas/EmployeeReportColumn" } }
    - type: object
      required: [scope, query, selected_ids]
      additionalProperties: false
      properties:
        scope: { const: SELECTED }
        query: { $ref: "#/components/schemas/EmployeeReportQuery" }
        selected_ids: { type: array, minItems: 1, maxItems: 50000, uniqueItems: true, items: { type: string, minLength: 1 } }
        columns: { type: array, uniqueItems: true, items: { $ref: "#/components/schemas/EmployeeReportColumn" } }
```

Operations:

| Method and path | Success | Permission |
|---|---|---|
| `POST /api/app/<module>/report/csv` | 200 `text/csv; charset=utf-8` | the read key, or `<module>:export` |
| `POST /api/app/<module>/report/print` | 200 `ResponseTableReport` inside the envelope | the read key |

Each operation lists 400, 401, 403, 409, 413, and 422. Check that the code generators handle a
non-JSON success response (`../references/table-report-core.md` → Contract).

Header labels for CSV come from the import header list when the dataset is importable, so the
file re-imports without renamed columns.

A dedicated CSV key, when needed, goes in `packages/contract/permissions.yaml` with its group, label,
level, and prerequisites, for example `<module>:export`. The generator writes the TypeScript and Go copies.
