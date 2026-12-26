// Server functions of the leave feature (ADR 0033 §1, §5). One function per JSON endpoint of `docs/modules/leave/api.md`.
// The adjustment CSV preview (multipart) and the template download are file routes, not server functions.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

// ── Employee, own rows ────────────────────────────────────────────────────────
export const leaveMyBalancesFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/me/balances", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/me/balances", "get", data));

export const leaveMyLedgerFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/me/ledger", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/me/ledger", "get", data));

// ── HR balances ───────────────────────────────────────────────────────────────
export const leaveBalanceListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/balances", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/balances", "get", data));

export const leaveBalanceDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/balances/{employee_id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/balances/{employee_id}", "get", data));

export const leaveBalanceLedgerFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/balances/{employee_id}/ledger", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/balances/{employee_id}/ledger", "get", data));

export const leaveAdjustFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/balances/{employee_id}/adjustments", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/balances/{employee_id}/adjustments", "post", data));

export const leaveEmployeeLookupFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/lookups/employees", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/lookups/employees", "get", data));

// ── Adjustment import ─────────────────────────────────────────────────────────
export const leaveImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/adjustment-imports/execute", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/adjustment-imports/execute", "post", data));

export const leaveImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/adjustment-imports/{import_id}/status", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/adjustment-imports/{import_id}/status", "get", data));

export const leaveImportListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/adjustment-imports", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/adjustment-imports", "get", data));

// ── Leave types ───────────────────────────────────────────────────────────────
export const leaveTypeListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/types", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/types", "get", data));

export const leaveTypeDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/types/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/types/{id}", "get", data));

export const leaveTypeCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/types", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/types", "post", data));

export const leaveTypeUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/types/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/types/{id}", "patch", data));

export const leaveTypeDeactivateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/types/{id}/deactivate", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/types/{id}/deactivate", "post", data));

export const leaveTypeActivateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/leave/types/{id}/activate", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/leave/types/{id}/activate", "post", data));
