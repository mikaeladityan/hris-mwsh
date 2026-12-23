// Server functions of the division and position import (ADR 0033 §1). The preview and the template go through the
// file route. Each target has its own contract paths, so each has its own functions.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const divisionImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions/import/execute", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/divisions/import/execute", "post", data));

export const divisionImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/divisions/import/status/{import_id}", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/rbac/divisions/import/status/{import_id}", "get", data),
  );

export const positionImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/positions/import/execute", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/rbac/positions/import/execute", "post", data));

export const positionImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/rbac/positions/import/status/{import_id}", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/rbac/positions/import/status/{import_id}", "get", data),
  );
