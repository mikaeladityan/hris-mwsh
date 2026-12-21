import { Hono } from "hono";
import { requireAnyPerm, requirePerm } from "../../../../middleware/permission.js";
import { validate } from "../../../../lib/validator.js";
import { RBAC_BODY_LIMIT, RBAC_READ_KEYS } from "../rbac.shared.js";
import { ParamRoleSchema, QueryRoleSchema, RequestRolePermissionSchema, RequestRoleSchema } from "./role.schema.js";
import {
    createRoleHandler,
    deleteRoleHandler,
    getRoleHandler,
    listRolesHandler,
    updateRolePermissionsHandler,
} from "./role.controller.js";
import type { RequestUser } from "../../../../types/index.js";

const roleRoute = new Hono<{ Variables: { user: RequestUser } }>();

roleRoute.get("/", requireAnyPerm(...RBAC_READ_KEYS), validate("query", QueryRoleSchema), listRolesHandler);
roleRoute.get("/:id", requireAnyPerm(...RBAC_READ_KEYS), validate("param", ParamRoleSchema), getRoleHandler);
roleRoute.post("/", requirePerm("system:role:manage"), validate("json", RequestRoleSchema), createRoleHandler);
roleRoute.put(
    "/:id/permissions",
    requirePerm("system:role:manage"),
    RBAC_BODY_LIMIT,
    validate("param", ParamRoleSchema),
    validate("json", RequestRolePermissionSchema),
    updateRolePermissionsHandler,
);
roleRoute.delete("/:id", requirePerm("system:role:manage"), validate("param", ParamRoleSchema), deleteRoleHandler);

export default roleRoute;
