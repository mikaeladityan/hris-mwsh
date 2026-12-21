import { Hono } from "hono";
import { requirePerm } from "../../../../middleware/permission.js";
import { requireSystem } from "../../../../middleware/system.js";
import { validate } from "../../../../lib/validator.js";
import { RequestActAsGrantSchema } from "./act-as-grant.schema.js";
import { ParamUserSchema } from "../user.schema.js";
import { getGrantHandler, revokeGrantHandler, setGrantHandler } from "./act-as-grant.controller.js";
import type { RequestUser } from "../../../../types/index.js";

// Mounted at /:id/act-as-grant. BR1: a system account only (requireSystem), on top of the user keys.
const actAsGrantRoute = new Hono<{ Variables: { user: RequestUser } }>();

actAsGrantRoute.get("/", requirePerm("user:read"), requireSystem, validate("param", ParamUserSchema), getGrantHandler);
actAsGrantRoute.put("/", requirePerm("user:update"), requireSystem, validate("param", ParamUserSchema), validate("json", RequestActAsGrantSchema), setGrantHandler);
actAsGrantRoute.delete("/", requirePerm("user:update"), requireSystem, validate("param", ParamUserSchema), revokeGrantHandler);

export default actAsGrantRoute;
