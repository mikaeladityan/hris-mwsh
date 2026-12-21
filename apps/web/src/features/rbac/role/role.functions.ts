// Server functions of the Role feature (ADR 0033 §1, §5). Each one checks the session first (BR4) and forwards one
// operation of the locked contract. A write uses POST so the CSRF middleware of `start.ts` checks it (§4).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const roleListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/roles", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/roles", "get", data));

export const roleDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/roles/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/roles/{id}", "get", data));

export const roleCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/roles", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/roles", "post", data));

export const roleUpdatePermissionsFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/roles/{id}/permissions", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/roles/{id}/permissions", "put", data));

export const roleRemoveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/roles/{id}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/roles/{id}", "delete", data));
