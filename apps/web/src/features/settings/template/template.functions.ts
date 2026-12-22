// Server functions of the Settings templates (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const templateListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/templates", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/templates", "get", data));

export const templateDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/templates/{key}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/templates/{key}", "get", data));

export const templateVersionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/templates/{key}/versions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/templates/{key}/versions", "get", data));

export const templateVersionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/templates/{key}/versions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/templates/{key}/versions", "post", data));
