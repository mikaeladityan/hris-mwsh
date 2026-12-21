// Server functions of the Position feature (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const positionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/positions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/positions", "get", data));

export const positionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/positions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/positions", "post", data));

export const positionUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/positions/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/positions/{id}", "patch", data));

export const positionSaveOrderFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/positions/order", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/positions/order", "put", data));

export const positionRemoveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/positions/{id}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/positions/{id}", "delete", data));
