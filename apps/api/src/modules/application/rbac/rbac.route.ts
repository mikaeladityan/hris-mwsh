import { Hono } from "hono";
import { authenticate } from "../../../middleware/auth.js";
import accountRoute from "./account/account.route.js";
import divisionRoute from "./division/division.route.js";
import permissionRoute from "./permission/permission.route.js";
import positionRoute from "./position/position.route.js";
import roleRoute from "./role/role.route.js";
import type { RequestUser } from "../../../types/index.js";

const rbacRoute = new Hono<{ Variables: { user: RequestUser } }>();

rbacRoute.use("*", authenticate);

rbacRoute.route("/divisions", divisionRoute);
rbacRoute.route("/positions", positionRoute);
rbacRoute.route("/roles", roleRoute);
rbacRoute.route("/permissions", permissionRoute);
rbacRoute.route("/accounts", accountRoute);

export default rbacRoute;
