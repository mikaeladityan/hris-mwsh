import { Hono } from "hono";
import { requirePerm } from "../../../../middleware/permission.js";
import { validate } from "../../../../lib/validator.js";
import { ParamRbacAccountSchema, QueryRbacAccountSchema, RequestRbacAccountRoleSchema } from "./account.schema.js";
import { assignAccountRoleHandler, listAccountsHandler } from "./account.controller.js";
import type { RequestUser } from "../../../../types/index.js";

const accountRoute = new Hono<{ Variables: { user: RequestUser } }>();

// Account data needs account:assign; RBAC_READ_KEYS are not enough (spec §7).
accountRoute.get("/", requirePerm("system:account:assign"), validate("query", QueryRbacAccountSchema), listAccountsHandler);
accountRoute.patch(
    "/:id/role",
    requirePerm("system:account:assign"),
    validate("param", ParamRbacAccountSchema),
    validate("json", RequestRbacAccountRoleSchema),
    assignAccountRoleHandler,
);

export default accountRoute;
