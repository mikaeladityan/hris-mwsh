# Template 05 — `<feature>.controller.ts`, `<feature>.route.ts`, Mount

## `<feature>.controller.ts`

Thin handlers: read the validated input, call one service function, write the activity log for a
mutation, return through `sendSuccess` (A04, S02, H05). No Prisma, no business `if`s.

```ts
import type { Context } from "hono";
import { sendSuccess, csvResponse } from "../../../lib/api.response.js";
import { getValidated } from "../../../lib/validator.js";
import { logActivity } from "../../../lib/activity-logger.js";
import * as supplierService from "./supplier.service.js";
import type { ParamSupplierDTO, QuerySupplierDTO, RequestSupplierDTO } from "./supplier.schema.js";
import type { RequestUser } from "../../../types/index.js";

export const listHandler = async (c: Context) => {
    const query = getValidated<QuerySupplierDTO>(c, "query");
    return sendSuccess(c, await supplierService.list(query), 200);
};

export const detailHandler = async (c: Context) => {
    const { slug } = getValidated<ParamSupplierDTO>(c, "param");
    return sendSuccess(c, await supplierService.detail(slug), 200);
};

export const createHandler = async (c: Context) => {
    const body = getValidated<RequestSupplierDTO>(c, "json");
    const actorEmail = (c.get("user") as RequestUser).email;
    const data = await supplierService.create(body, actorEmail);
    await logActivity(c, "CREATE", `Supplier: ${data.name} [${data.code}]`);
    return sendSuccess(c, data, 201);
};

export const updateHandler = async (c: Context) => {
    const { slug } = getValidated<ParamSupplierDTO>(c, "param");
    const body = getValidated<Partial<RequestSupplierDTO>>(c, "json");
    const actorEmail = (c.get("user") as RequestUser).email;
    const data = await supplierService.update(slug, body, actorEmail);
    await logActivity(c, "UPDATE", `Supplier: ${data.name} [${data.code}]`);
    return sendSuccess(c, data, 200);
};

export const softDeleteHandler = async (c: Context) => {
    const { slug } = getValidated<ParamSupplierDTO>(c, "param");
    const actorEmail = (c.get("user") as RequestUser).email;
    const data = await supplierService.softDelete(slug, actorEmail);
    await logActivity(c, "DELETE", `Soft deleted supplier ${slug}`);
    return sendSuccess(c, data, 200);
};

export const exportHandler = async (c: Context) => {
    const query = getValidated<QuerySupplierDTO>(c, "query");
    const buffer = await supplierService.exportCsv(query);
    return csvResponse(buffer, `suppliers-export-${Date.now()}.csv`);
};
```

- Import the service as a namespace: `import * as supplierService`.
- The actor comes from the token: `(c.get("user") as RequestUser).email` (and `.id` when the
  service needs the account id). Never from the body (S10).
- `hasPerm(c, key)` (from `src/lib/validator.ts`) strips RBAC-gated response fields; it mirrors
  the `is_system` bypass of `requirePerm`.
- A document action with a replay: `if (replayed) return sendSuccess(c, document, 200);` before
  `logActivity`, so a retry writes no second log row (`reject.controller.ts`).
- PATCH of a subset uses `Pick<RequestFeatureDTO, "field">` inline.

## `<feature>.route.ts`

```ts
import { Hono } from "hono";
import { requirePerm } from "../../../middleware/permission.js";
import { validate } from "../../../lib/validator.js";
import { PERMISSIONS } from "../../../lib/permissions.js";
import { ParamSupplierSchema, QuerySupplierSchema, RequestSupplierSchema } from "./supplier.schema.js";
import { createHandler, detailHandler, exportHandler, listHandler, softDeleteHandler, updateHandler } from "./supplier.controller.js";
import importRoute from "./import/import.route.js";
import type { RequestUser } from "../../../types/index.js";

const supplierRoute = new Hono<{ Variables: { user: RequestUser } }>();

// Sub-routers and static paths BEFORE dynamic /:slug — Hono matches top-down.
supplierRoute.route("/import", importRoute);

supplierRoute.get("/", requirePerm(PERMISSIONS.supplier.read), validate("query", QuerySupplierSchema), listHandler);
supplierRoute.post("/", requirePerm(PERMISSIONS.supplier.create), validate("json", RequestSupplierSchema), createHandler);
supplierRoute.get(
    "/export",
    requirePerm(PERMISSIONS.supplier.read),
    validate("query", QuerySupplierSchema.omit({ page: true, take: true })),
    exportHandler,
);

supplierRoute.get("/:slug", requirePerm(PERMISSIONS.supplier.read), validate("param", ParamSupplierSchema), detailHandler);
supplierRoute.put(
    "/:slug",
    requirePerm(PERMISSIONS.supplier.update),
    validate("param", ParamSupplierSchema),
    validate("json", RequestSupplierSchema.partial()),   // derived inline, never exported (H01)
    updateHandler,
);
supplierRoute.delete("/:slug", requirePerm(PERMISSIONS.supplier.delete), validate("param", ParamSupplierSchema), softDeleteHandler);

export default supplierRoute;   // R006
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
import supplierRoute from "./suppliers/supplier.route.js";
appRoutes.route("/suppliers", supplierRoute);

// a sub-feature — in the parent route, before the parent's /:slug routes
supplierRoute.route("/fragrance", fragranceRoute);
```

`app.routes.ts` already applies `authenticate` and `requireActive`. Never mount an application
route in `src/app.ts`.
