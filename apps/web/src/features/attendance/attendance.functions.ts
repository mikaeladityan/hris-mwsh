// Server functions of the attendance feature (ADR 0033 §1, §5). One function per JSON endpoint of
// `docs/modules/attendance/api.md`. The multipart Clock In and Clock Out go through the BFF punch route
// (`punch-route.server.ts`), and the CSV data pull is a file route of T30: neither is a server function.
// Every `/me/` call uses the own token: an act-as session never punches or reads for the target (BR35).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

// ── Employee, own rows ────────────────────────────────────────────────────────
export const attendanceTodayFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/me/today", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/me/today", "get", { ...data, tokenKind: "own" }));

export const attendanceChallengeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/me/challenges", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/me/challenges", "post", { ...data, tokenKind: "own" }));

export const attendanceBreakStartFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/me/breaks/start", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/me/breaks/start", "post", { ...data, tokenKind: "own" }));

export const attendanceBreakEndFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/me/breaks/end", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/me/breaks/end", "post", { ...data, tokenKind: "own" }));

export const attendanceMyHistoryFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/me/history", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/me/history", "get", { ...data, tokenKind: "own" }));

export const attendanceMyEvidenceFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/me/punches/{id}/evidence", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/attendance/me/punches/{id}/evidence", "get", { ...data, tokenKind: "own" }),
  );

// ── HR and managers ───────────────────────────────────────────────────────────
export const attendanceRecordListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/records", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/records", "get", data));

export const attendanceRecordDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/records/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/records/{id}", "get", data));

export const attendanceRecordEvidenceFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/records/{id}/evidence", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/records/{id}/evidence", "get", data));

export const attendanceCorrectFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/records/{id}/corrections", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/records/{id}/corrections", "post", data));

export const attendanceAbsenceFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/absences", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/absences", "post", data));

export const attendanceAnomalyListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/anomalies", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/anomalies", "get", data));

export const attendanceEmployeeLookupFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/lookups/employees", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/lookups/employees", "get", data));

export const attendanceGeofenceListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/geofences", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/geofences", "get", data));

export const attendanceGeofenceDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/geofences/{locationId}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/geofences/{locationId}", "get", data));

export const attendanceGeofenceVersionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/geofences/{locationId}/versions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/geofences/{locationId}/versions", "post", data));

export const attendanceGeofenceVersionCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/geofences/{locationId}/versions/{versionId}/cancel", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/attendance/geofences/{locationId}/versions/{versionId}/cancel", "post", data),
  );

export const attendanceExceptionListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/geofence-exceptions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/geofence-exceptions", "get", data));

export const attendanceExceptionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/geofence-exceptions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/geofence-exceptions", "post", data));

export const attendanceExceptionCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/geofence-exceptions/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/geofence-exceptions/{id}/cancel", "post", data));

export const attendanceExportPrintFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/export/print", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/export/print", "get", data));

export const attendanceCorrectionReportFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/attendance/reports/corrections", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/attendance/reports/corrections", "get", data));
