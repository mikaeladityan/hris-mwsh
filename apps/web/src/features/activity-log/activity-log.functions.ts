// Server functions of the activity log (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const activityLogListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/activity-logs", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/activity-logs", "get", data));

export const activityLogCleanFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/activity-logs/clean", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/activity-logs/clean", "post", data));

export const activityLogCleanStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/activity-logs/clean/{jobId}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/activity-logs/clean/{jobId}", "get", data));
