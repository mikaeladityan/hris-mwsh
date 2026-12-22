// Server functions of the Settings catalog, versions, impact, and history (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const parameterListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/parameters", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/parameters", "get", data));

export const parameterDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/parameters/{key}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/parameters/{key}", "get", data));

export const parameterVersionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/parameters/{key}/versions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/parameters/{key}/versions", "get", data));

export const parameterVersionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/parameters/{key}/versions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/parameters/{key}/versions", "post", data));

export const parameterVersionUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/parameters/{key}/versions/{versionId}", "put">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/parameters/{key}/versions/{versionId}", "put", data),
  );

export const parameterVersionCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/parameters/{key}/versions/{versionId}/cancel", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/parameters/{key}/versions/{versionId}/cancel", "post", data),
  );

export const parameterImpactFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/parameters/{key}/impact", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/parameters/{key}/impact", "get", data));

export const parameterHistoryListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/history", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/history", "get", data));
