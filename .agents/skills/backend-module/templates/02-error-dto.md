# Step 2 and 4 — Contract (OpenAPI) and `errors.go`

The wire contract is the OpenAPI spec in `packages/contract/openapi/` (ADR 0032). There is no hand-written
wire struct in Go and no Zod wire schema. A contract change starts in the spec.

## Spec files

| File | Holds |
|---|---|
| `packages/contract/openapi/paths/<module>.yaml` | One entry per path and method: `operationId`, `tags`, `x-permission`, parameters, request body, responses |
| `packages/contract/openapi/components/<module>.yaml` | Request and response schemas, enums |
| `packages/contract/openapi/openapi.yaml` | The tag and one `$ref` per path |

Copy `packages/contract/openapi/paths/master.yaml` and `packages/contract/openapi/components/master.yaml`.

```yaml
# paths/employee.yaml
/api/app/employee:
  get:
    operationId: employeeList
    tags: [employee]
    summary: List employees
    x-permission: "employee:read"
    parameters:
      - name: page
        in: query
        schema: { type: integer, minimum: 1, default: 1 }
      - name: take
        in: query
        schema: { type: integer, minimum: 1, maximum: 500, default: 20 }
    responses:
      "200":
        description: A page of employees.
        content:
          application/json:
            schema:
              allOf:
                - $ref: "../components/common.yaml#/SuccessEnvelope"
                - type: object
                  properties:
                    data:
                      $ref: "../components/employee.yaml#/ResponseEmployeeList"
      "401":
        $ref: "../components/responses.yaml#/Unauthorized"
      "403":
        $ref: "../components/responses.yaml#/Forbidden"
      "422":
        $ref: "../components/responses.yaml#/ValidationFailed"
```

- Every operation names its key in `x-permission` (S01). `x-guards` lists extra guards (`forbid-act-as`, `system-only`).
- Name schemas `Request<Feature><Action>` and `Response<Feature>`. A per-operation request schema needs a real shape
  difference (create-only field, required `version`, different bounds), as H01 says.
- Set `maxLength` on every string, `maxItems` on every array, and the page-size maximum on every list (S22).
- A paged list uses the shared list shape of `packages/contract/openapi/components/common.yaml` (`PagedMeta`, `QueryEcho`; ADR 0032 §6).
  Copy the `page` and `take` parameters of `paths/master.yaml`.
- Do not let a request carry `status`, a price, `created_by`, or a document number (S10).
- After an edit, run `bun run --cwd packages/contract generate`. It writes `apps/api/internal/contract/api.gen.go`,
  `packages/contract/src/api.gen.ts`, and the bundled spec. Commit them with the spec.
- Run `bun run --cwd packages/contract gate`.

The Go side uses the generated types: `contract.RequestEmployeeCreate`, `contract.ResponseEmployee`.
The request validator (`d.Validate`) checks each request against the spec before the handler runs.

## `errors.go`

Error factories return `*httpx.AppError`. Copy `apps/api/internal/modules/user/errors.go`.

```go
package employee

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func errEmployeeNotFound() *httpx.AppError { return httpx.NotFound("Karyawan tidak ditemukan", "") }

func errEmployeeEmailTaken() *httpx.AppError {
	return httpx.Conflict("Email karyawan sudah digunakan", "", nil)
}

const pgUniqueViolation = "23505"

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
```

- Constructors: `httpx.NotFound`, `BadRequest`, `Unauthorized`, `Forbidden`, `Validation`, `Conflict`, `TooManyRequests`
  (`apps/api/internal/platform/httpx/errors.go`). The second argument is a stable `UPPER_SNAKE` code, or `""` for the default (E01).
- Message text is Indonesian when the web app shows it. Do not return internal error text and do not build a 500 by hand (E04, E05).
- Only `httpx.WriteError` renders an error. A handler returns it.
- A rule that the schema cannot state (trim, at least one field) returns `httpx.Validation("Validasi gagal", []issue{...})`.
