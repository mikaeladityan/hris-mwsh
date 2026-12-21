// Server function of the master user list (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall, requireSessionMiddleware } from "@/lib/session-context.server";

export const masterUserListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/master/users", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/master/users", "get", data));
