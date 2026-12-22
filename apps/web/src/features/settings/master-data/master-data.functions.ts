// Server functions of the Settings master data: companies, locations, reference list items (ADR 0033 §1, §5).
// A write is a POST server function even when the API method is PATCH or DELETE: CSRF relies on it.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const companyListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/companies", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/companies", "get", data));

export const companyCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/companies", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/companies", "post", data));

export const companyUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/companies/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/companies/{id}", "patch", data));

export const companyDeleteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/companies/{id}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/companies/{id}", "delete", data));

export const locationListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/locations", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/locations", "get", data));

export const locationCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/locations", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/locations", "post", data));

export const locationUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/locations/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/locations/{id}", "patch", data));

export const locationDeleteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/locations/{id}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/locations/{id}", "delete", data));

export const referenceItemListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/reference-lists/{kind}/items", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/reference-lists/{kind}/items", "get", data),
  );

export const referenceItemCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/reference-lists/{kind}/items", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/reference-lists/{kind}/items", "post", data),
  );

export const referenceItemUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/reference-lists/{kind}/items/{id}", "patch">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/reference-lists/{kind}/items/{id}", "patch", data),
  );

export const referenceItemDeleteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/reference-lists/{kind}/items/{id}", "delete">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/reference-lists/{kind}/items/{id}", "delete", data),
  );
