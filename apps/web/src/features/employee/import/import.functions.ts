// Server functions of the employee import (ADR 0033 §1, §5). One per JSON endpoint of `employee/api.md` → Import.
// The upload and the two CSV downloads are file routes (`app/api/files/employee-import*.ts`), not server functions.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const importConfigFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/config", "get", data));

export const importListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/batches", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/batches", "get", data));

export const importDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/batches/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/batches/{id}", "get", data));

export const importRowsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/batches/{id}/rows", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/batches/{id}/rows", "get", data));

export const importSubmitFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/batches/{id}/submit", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/batches/{id}/submit", "post", data));

export const importApproveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/batches/{id}/approve", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/batches/{id}/approve", "post", data));

export const importRejectFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/batches/{id}/reject", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/batches/{id}/reject", "post", data));

export const importCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/import/batches/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/import/batches/{id}/cancel", "post", data));
