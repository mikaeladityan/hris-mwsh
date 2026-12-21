// Server functions of the Division feature (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const divisionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions", "get", data));

export const divisionTreeFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions/tree", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions/tree", "get", data));

export const divisionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions", "post", data));

export const divisionUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions/{id}", "patch", data));

export const divisionChangeVisibilityFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions/{id}/visibility", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions/{id}/visibility", "patch", data));

export const divisionHardDeleteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions/{id}/hard", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions/{id}/hard", "delete", data));
