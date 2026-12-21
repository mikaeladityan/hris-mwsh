import { Hono } from "hono";
import { requirePerm } from "../../../middleware/permission.js";
import { validate } from "../../../lib/validator.js";
import {
  QueryActivityLogSchema,
  RequestActivityLogSchema,
  ParamActivityLogSchema,
} from "./activity-log.schema.js";
import {
  listActivityLogsHandler,
  enqueueCleanHandler,
  cleanStatusHandler,
} from "./activity-log.controller.js";

const activityLogRoute = new Hono();

activityLogRoute.get(
  "/",
  requirePerm("activity_log:read"),
  validate("query", QueryActivityLogSchema),
  listActivityLogsHandler
);

activityLogRoute.post(
  "/clean",
  requirePerm("activity_log:clean"),
  validate("json", RequestActivityLogSchema),
  enqueueCleanHandler
);

activityLogRoute.get(
  "/clean/:jobId",
  requirePerm("activity_log:clean"),
  validate("param", ParamActivityLogSchema),
  cleanStatusHandler
);

export default activityLogRoute;
