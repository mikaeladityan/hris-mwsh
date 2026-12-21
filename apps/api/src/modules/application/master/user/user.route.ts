import { Hono } from "hono";
import { requirePerm } from "../../../../middleware/permission.js";
import { validate } from "../../../../lib/validator.js";
import { QueryMasterUserSchema } from "./user.schema.js";
import { listMasterUsersHandler } from "./user.controller.js";

const masterUserRoute = new Hono();

masterUserRoute.get(
  "/",
  requirePerm("master:user:read"),
  validate("query", QueryMasterUserSchema),
  listMasterUsersHandler,
);

export default masterUserRoute;
