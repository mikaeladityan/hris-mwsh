// Server functions of the overtime feature (ADR 0033 §1, §5). One function per endpoint of `docs/modules/overtime/api.md`.
// A decision on an order has no function here: it runs in the approval queue (`features/permohonan`).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

// ── Employee, own rows ────────────────────────────────────────────────────────
export const overtimeMeOrderListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/me/orders", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/me/orders", "get", data));

export const overtimeMeOrderGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/me/orders/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/me/orders/{id}", "get", data));

export const overtimeMeOrderAcceptFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/me/orders/{id}/accept", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/me/orders/{id}/accept", "post", data));

export const overtimeMeOrderDeclineFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/me/orders/{id}/decline", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/me/orders/{id}/decline", "post", data));

// ── Orders ────────────────────────────────────────────────────────────────────
export const overtimeOrderListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/orders", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/orders", "get", data));

export const overtimeOrderGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/orders/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/orders/{id}", "get", data));

// The preview writes nothing, but it is a POST of the contract, so it is a POST server function.
export const overtimeOrderPreviewFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/orders/preview", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/orders/preview", "post", data));

export const overtimeOrderCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/orders", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/orders", "post", data));

export const overtimeOrderCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/orders/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/orders/{id}/cancel", "post", data));

export const overtimeLookupEmployeesFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/lookups/employees", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/lookups/employees", "get", data));

// ── Realizations ──────────────────────────────────────────────────────────────
export const overtimeRealizationListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/realizations", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/realizations", "get", data));

export const overtimeRealizationGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/realizations/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/realizations/{id}", "get", data));

export const overtimeRealizationVerifyFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/realizations/{id}/verifications", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/realizations/{id}/verifications", "post", data));

// ── Holiday work ──────────────────────────────────────────────────────────────
export const overtimeHolidayWorkListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/holiday-work", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/holiday-work", "get", data));

export const overtimeHolidayWorkDecideFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/overtime/holiday-work/{id}/decisions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/overtime/holiday-work/{id}/decisions", "post", data));
