// Server functions of the act-as grant of a user (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const actAsGrantGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/act-as-grant", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/act-as-grant", "get", data));

export const actAsGrantSaveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/act-as-grant", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/act-as-grant", "put", data));

export const actAsGrantRevokeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/act-as-grant", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/act-as-grant", "delete", data));
