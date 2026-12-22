// Server functions of the Settings lookups: read-only, no permission key, active session only (ADR 0036 decision 8).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const lookupCompanyListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/lookups/companies", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/lookups/companies", "get", data));

export const lookupLocationListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/lookups/locations", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/lookups/locations", "get", data));

export const lookupReferenceItemListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/lookups/reference-lists/{kind}", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/lookups/reference-lists/{kind}", "get", data),
  );
