import { Hono } from "hono";
import { requireAnyPerm } from "../../../../middleware/permission.js";
import { RBAC_READ_KEYS } from "../rbac.shared.js";
import { listPermissionsHandler } from "./permission.controller.js";
import type { RequestUser } from "../../../../types/index.js";

const permissionRoute = new Hono<{ Variables: { user: RequestUser } }>();

permissionRoute.get("/", requireAnyPerm(...RBAC_READ_KEYS), listPermissionsHandler);

export default permissionRoute;
