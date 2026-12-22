// Server functions of the RBAC account feature (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const accountListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/accounts", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/accounts", "get", data));

export const accountAssignRoleFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/accounts/{id}/role", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/accounts/{id}/role", "patch", data));

export const accountCompaniesFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/accounts/{id}/companies", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/accounts/{id}/companies", "get", data));

export const accountReplaceCompaniesFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/accounts/{id}/companies", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/accounts/{id}/companies", "put", data));
