# Template — OpenAPI import contract

**Pattern (no HRIS implementation yet).** Path: `packages/contract/openapi/paths/<module>.yaml`
for the operations and `packages/contract/openapi/components/` for shared schemas. ADR 0032 owns
the layout. Read the existing files first and match their style. Replace `<X>`, `<module>`, and the
columns. Run `bun run --cwd packages/contract gate` after the edit. It writes the generated
TypeScript and Go files. Commit them with the spec.

```yaml
# components: schemas of the import contract
EmployeeImportMode:
  type: string
  enum: [skip, update]
EmployeeImportState:
  type: string
  enum: [queued, active, completed, failed]
EmployeeImportPreviewRow:
  type: object
  required: [row_number, slug, code, name, errors, warnings]
  properties:
    row_number: { type: integer, minimum: 2 }   # row 1 is the header
    slug: { type: [string, "null"] }
    code: { type: [string, "null"] }
    name: { type: string }
    errors: { type: array, items: { type: string } }
    warnings: { type: array, items: { type: string } }
ResponseEmployeeImportPreview:
  type: object
  required: [import_id, total, valid, invalid, rows]
  properties:
    import_id: { type: string, format: uuid }
    total: { type: integer, minimum: 0 }
    valid: { type: integer, minimum: 0 }
    invalid: { type: integer, minimum: 0 }
    rows: { type: array, items: { $ref: "#/components/schemas/EmployeeImportPreviewRow" } }
RequestEmployeeImport:
  type: object
  required: [import_id, mode]
  additionalProperties: false
  properties:
    import_id: { type: string, format: uuid }
    mode: { $ref: "#/components/schemas/EmployeeImportMode" }
ResponseEnqueueEmployeeImport:
  type: object
  required: [import_id, state]
  properties:
    import_id: { type: string, format: uuid }
    state: { $ref: "#/components/schemas/EmployeeImportState" }
ResponseEmployeeImportResult:
  type: object
  required: [import_id, total, created, updated, skipped, issues]
  properties:
    import_id: { type: string, format: uuid }
    total: { type: integer, minimum: 0 }
    created: { type: integer, minimum: 0 }
    updated: { type: integer, minimum: 0 }
    skipped: { type: integer, minimum: 0 }
    issues:
      type: array
      items:
        type: object
        required: [row_number, message]
        properties:
          row_number: { type: integer, minimum: 2 }
          message: { type: string }
ResponseEmployeeImportStatus:
  type: object
  required: [import_id, state, progress, attempts_made, failed_reason, result]
  properties:
    import_id: { type: string, format: uuid }
    state: { $ref: "#/components/schemas/EmployeeImportState" }
    progress: { type: number, minimum: 0, maximum: 100 }
    attempts_made: { type: integer, minimum: 0 }
    failed_reason: { type: [string, "null"] }
    result:   # null until the first chunk or completion
      oneOf:
        - { $ref: "#/components/schemas/ResponseEmployeeImportResult" }
        - { type: "null" }
```

Paths (operation IDs follow the style of the existing spec):

| Method and path | Request | Success |
|---|---|---|
| `POST /api/app/<module>/import/preview` | `multipart/form-data` with one `file` | 201 `ResponseEmployeeImportPreview` |
| `GET /api/app/<module>/import/preview/{import_id}` | – | 200 `ResponseEmployeeImportPreview` |
| `POST /api/app/<module>/import/execute` | `RequestEmployeeImport` | 202 `ResponseEnqueueEmployeeImport` |
| `GET /api/app/<module>/import/status/{import_id}` | – | 200 `ResponseEmployeeImportStatus` |

Each success body uses the envelope that `components/` defines (ADR 0032 item 6). Each operation
names its permission key and its 400, 401, 403, 404, 409, and 413 responses.

Header list: the column headers and the required subset are an open choice
(`../references/reference-implementations.md` → Choices that ADR 0031–0034 do not make).

Go side, not in the spec (J04): the River args struct, the job kind constant, and the cache key
prefix. See `../references/backend.md` → Execute.

The permission key goes in `packages/contract/permissions.yaml`, with its group, label, level, and
prerequisites, for example `<module>:import`. The generator writes the TypeScript and Go copies.
