// Server function of the permission catalog (ADR 0033 §1, §5). Read-only.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const permissionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/permissions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/permissions", "get", data));
