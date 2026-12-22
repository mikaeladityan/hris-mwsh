// Server function of the Settings scope targets (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const scopeTargetListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/scope-targets", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/scope-targets", "get", data));
