// Server functions of the Settings workflows (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const workflowListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/workflows", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/workflows", "get", data));

export const workflowDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/workflows/{key}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/workflows/{key}", "get", data));

export const workflowVersionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/workflows/{key}/versions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/workflows/{key}/versions", "get", data));

export const workflowVersionDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/workflows/{key}/versions/{versionId}", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/workflows/{key}/versions/{versionId}", "get", data),
  );

export const workflowVersionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/workflows/{key}/versions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/workflows/{key}/versions", "post", data));
