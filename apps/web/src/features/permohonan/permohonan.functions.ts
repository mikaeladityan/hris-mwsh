// Server functions of the permohonan feature (ADR 0033 §1, §5). One function per JSON endpoint of `docs/modules/permohonan/api.md`.
// The multipart create with files (`/me/requests`, `/requests`) is a file route (T114), not a server function. The JSON
// create below serves a request without a file.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

// ── Employee, own rows (`/me/`, no permission key) ────────────────────────────
export const permohonanMeFormOptionsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/form-options", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/form-options", "get", data));

export const permohonanMePreviewFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/requests/preview", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/requests/preview", "post", data));

export const permohonanMeCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/requests", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/requests", "post", data));

export const permohonanMeListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/requests", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/requests", "get", data));

export const permohonanMeGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/requests/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/requests/{id}", "get", data));

export const permohonanMeCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/requests/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/requests/{id}/cancel", "post", data));

export const permohonanMeCancellationFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/requests/{id}/cancellations", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/requests/{id}/cancellations", "post", data));

export const permohonanMeAttachmentUrlFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/me/requests/{id}/attachments/{aid}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/me/requests/{id}/attachments/{aid}", "get", data));

// ── Approval queue ────────────────────────────────────────────────────────────
export const permohonanInboxListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/inbox", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/inbox", "get", data));

export const permohonanInboxOvertimeOrderGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/inbox/overtime-orders/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/inbox/overtime-orders/{id}", "get", data));

export const permohonanInboxOvertimeOrderDecideFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/inbox/overtime-orders/{id}/decisions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/inbox/overtime-orders/{id}/decisions", "post", data));

// ── HR and approver reads, decision ───────────────────────────────────────────
export const permohonanListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/requests", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/requests", "get", data));

export const permohonanGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/requests/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/requests/{id}", "get", data));

export const permohonanAttachmentUrlFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/requests/{id}/attachments/{aid}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/requests/{id}/attachments/{aid}", "get", data));

export const permohonanDecideFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/requests/{id}/decisions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/requests/{id}/decisions", "post", data));

// ── HR create on behalf (`permohonan:create:onbehalf`) ────────────────────────
export const permohonanFormOptionsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/form-options", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/form-options", "get", data));

export const permohonanPreviewFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/requests/preview", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/requests/preview", "post", data));

export const permohonanCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/requests", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/requests", "post", data));

export const permohonanLookupEmployeesFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/permohonan/lookups/employees", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/permohonan/lookups/employees", "get", data));
