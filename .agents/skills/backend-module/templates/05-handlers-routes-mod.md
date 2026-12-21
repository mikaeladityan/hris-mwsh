# Template 05 — `<feature>.controller.ts`, `<feature>.route.ts`, Mount

## `<feature>.controller.ts`

Thin handlers: read the validated input, call one service function, write the activity log for a
mutation, return through `sendSuccess` (A04, S02, H05). No Prisma, no business `if`s.

```ts
import type { Context } from "hono";
import { sendSuccess, csvResponse } from "../../../lib/api.response.js";
import { getValidated } from "../../../lib/validator.js";
import { logActivity } from "../../../lib/activity-logger.js";
import * as employeeService from "./employee.service.js";
import type { ParamEmployeeDTO, QueryEmployeeDTO, RequestEmployeeDTO } from "./employee.schema.js";
import type { RequestUser } from "../../../types/index.js";

export const listHandler = async (c: Context) => {
    const query = getValidated<QueryEmployeeDTO>(c, "query");
    return sendSuccess(c, await employeeService.list(query), 200);
};

export const detailHandler = async (c: Context) => {
    const { slug } = getValidated<ParamEmployeeDTO>(c, "param");
    return sendSuccess(c, await employeeService.detail(slug), 200);
};

export const createHandler = async (c: Context) => {
    const body = getValidated<RequestEmployeeDTO>(c, "json");
    const actorEmail = (c.get("user") as RequestUser).email;
    const data = await employeeService.create(body, actorEmail);
    await logActivity(c, "CREATE", `Karyawan: ${data.name} [${data.code}]`);
    return sendSuccess(c, data, 201);
};

export const updateHandler = async (c: Context) => {
    const { slug } = getValidated<ParamEmployeeDTO>(c, "param");
    const body = getValidated<Partial<RequestEmployeeDTO>>(c, "json");
    const actorEmail = (c.get("user") as RequestUser).email;
    const data = await employeeService.update(slug, body, actorEmail);
    await logActivity(c, "UPDATE", `Karyawan: ${data.name} [${data.code}]`);
    return sendSuccess(c, data, 200);
};

export const softDeleteHandler = async (c: Context) => {
    const { slug } = getValidated<ParamEmployeeDTO>(c, "param");
    const actorEmail = (c.get("user") as RequestUser).email;
    const data = await employeeService.softDelete(slug, actorEmail);
    await logActivity(c, "DELETE", `Soft deleted employee ${slug}`);
    return sendSuccess(c, data, 200);
};

export const exportHandler = async (c: Context) => {
    const query = getValidated<QueryEmployeeDTO>(c, "query");
    const buffer = await employeeService.exportCsv(query);
    return csvResponse(buffer, `employees-export-${Date.now()}.csv`);
};
```

- Import the service as a namespace: `import * as employeeService`.
- The actor comes from the token: `(c.get("user") as RequestUser).email` (and `.id` when the
  service needs the account id). Never from the body (S10).
- `hasPerm(c, key)` (from `src/lib/validator.ts`) strips RBAC-gated response fields; it mirrors
  the `is_system` bypass of `requirePerm`.
- A document action with a replay: `if (replayed) return sendSuccess(c, document, 200);` before
  `logActivity`, so a retry writes no second log row.
- PATCH of a subset uses `Pick<RequestFeatureDTO, "field">` inline.

## `<feature>.route.ts`

```ts
import { Hono } from "hono";
import { requirePerm } from "../../../middleware/permission.js";
import { validate } from "../../../lib/validator.js";
import { PERMISSIONS } from "../../../lib/permissions.js";
import { ParamEmployeeSchema, QueryEmployeeSchema, RequestEmployeeSchema } from "./employee.schema.js";
import { createHandler, detailHandler, exportHandler, listHandler, softDeleteHandler, updateHandler } from "./employee.controller.js";
import importRoute from "./import/import.route.js";
import type { RequestUser } from "../../../types/index.js";

const employeeRoute = new Hono<{ Variables: { user: RequestUser } }>();

// Sub-routers and static paths BEFORE dynamic /:slug — Hono matches top-down.
employeeRoute.route("/import", importRoute);

employeeRoute.get("/", requirePerm(PERMISSIONS.employee.read), validate("query", QueryEmployeeSchema), listHandler);
employeeRoute.post("/", requirePerm(PERMISSIONS.employee.create), validate("json", RequestEmployeeSchema), createHandler);
employeeRoute.get(
    "/export",
    requirePerm(PERMISSIONS.employee.read),
    validate("query", QueryEmployeeSchema.omit({ page: true, take: true })),
    exportHandler,
);

employeeRoute.get("/:slug", requirePerm(PERMISSIONS.employee.read), validate("param", ParamEmployeeSchema), detailHandler);
employeeRoute.put(
    "/:slug",
    requirePerm(PERMISSIONS.employee.update),
    validate("param", ParamEmployeeSchema),
    validate("json", RequestEmployeeSchema.partial()),   // derived inline, never exported (H01)
    updateHandler,
);
employeeRoute.delete("/:slug", requirePerm(PERMISSIONS.employee.delete), validate("param", ParamEmployeeSchema), softDeleteHandler);

export default employeeRoute;   // R006
```

- Order per registration: `requirePerm` → (`bodyLimit`) → `validate(...)` → handler (S01, S06, H02, H03).
- `PERMISSIONS.<group>.<leaf>` (re-exported by `src/lib/permissions.ts`) or the literal key; both
  are typed as `PermissionKey`, so a key outside the registry does not compile.
- Every route has its own `requirePerm`, including `/export`, `/import/*`, `/sheet/*`, and
  `/report/*` (BSEC001). S01 exceptions (authenticated-only under `me/`, global lookup read):
  `../../backend-dev-flow/references/rules/security.md` → S01.
- The `Variables: { user: RequestUser }` generic types `c.get("user")`.

## Mount

```ts
// a new top-level feature — src/modules/application/app.routes.ts
import employeeRoute from "./employee/employee.route.js";
appRoutes.route("/employee", employeeRoute);

// a sub-feature — in the parent route, before the parent's dynamic routes
rbacRoute.route("/divisions", divisionRoute);
```

`app.routes.ts` already applies `authenticate` and `requireActive`. Never mount an application
route in `src/app.ts`.
