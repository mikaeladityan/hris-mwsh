// Server functions of the schedule feature (ADR 0033 §1, §5). One per endpoint of `schedule/api.md`.
// A read is GET. Every state-changing call is POST at the server function (CSRF in `start.ts`), whatever its API method is.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

// ── Patterns and versions ─────────────────────────────────────────────────────
export const schedulePatternListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/patterns", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/patterns", "get", data));

export const schedulePatternCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/patterns", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/patterns", "post", data));

export const schedulePatternDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/patterns/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/patterns/{id}", "get", data));

export const schedulePatternUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/patterns/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/patterns/{id}", "patch", data));

export const scheduleVersionCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/patterns/{id}/versions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/patterns/{id}/versions", "post", data));

export const scheduleVersionUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/patterns/{id}/versions/{version_id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/patterns/{id}/versions/{version_id}", "patch", data));

export const scheduleVersionCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/patterns/{id}/versions/{version_id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/patterns/{id}/versions/{version_id}/cancel", "post", data));

// ── Assignments ───────────────────────────────────────────────────────────────
export const scheduleAssignmentListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/assignments", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/assignments", "get", data));

export const scheduleAssignmentCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/assignments", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/assignments", "post", data));

export const scheduleAssignmentEndFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/assignments/{id}/end", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/assignments/{id}/end", "post", data));

export const scheduleAssignmentCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/assignments/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/assignments/{id}/cancel", "post", data));

export const scheduleEmployeeLookupFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/lookups/employees", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/lookups/employees", "get", data));

/** The earliest start date of a new pattern or assignment of a company (BR57, AC125). A lookup: it needs no key. */
export const scheduleStartDateFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/lookups/start-date", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/lookups/start-date", "get", data));

// ── Siklus (BR52) ─────────────────────────────────────────────────────────────
export const scheduleCycleListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/cycles", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/cycles", "get", data));

export const scheduleCycleCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/cycles", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/cycles", "post", data));

export const scheduleCycleDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/cycles/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/cycles/{id}", "get", data));

export const scheduleCycleReplaceFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/cycles/{id}", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/cycles/{id}", "put", data));

export const scheduleCycleUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/cycles/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/cycles/{id}", "patch", data));

/** The Settings defaults of "Atur Jam Kerja" (BR59, AC125). The key is `schedule:manage`: the form needs no `settings:read`. */
export const schedulePatternDefaultsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/lookups/pattern-defaults", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/lookups/pattern-defaults", "get", data));

// ── Rosters ───────────────────────────────────────────────────────────────────
export const scheduleRosterListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters", "get", data));

export const scheduleRosterCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters", "post", data));

export const scheduleBulkFillFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/bulk-fill", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/bulk-fill", "post", data));

/** The board of a location and a period start. It writes nothing; a chain with no roster answers a blank board (BR54). */
export const scheduleRosterBoardFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/board", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/board", "get", data));

export const scheduleRosterDetailFn =createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}", "get", data));

export const scheduleEntriesSaveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/entries", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/entries", "put", data));

export const scheduleCopyPreviousFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/copy-previous", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/copy-previous", "post", data));

export const scheduleRosterCandidatesFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/candidates", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/candidates", "get", data));

export const scheduleRosterSubmitFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/submit", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/submit", "post", data));

export const scheduleRosterReturnFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/return", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/return", "post", data));

export const scheduleRosterApproveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/approve", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/approve", "post", data));

export const scheduleRosterLockFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/lock", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/lock", "post", data));

export const scheduleRosterRevisionFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/revisions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/revisions", "post", data));

export const scheduleRosterCorrectionFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/rosters/{id}/corrections", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/rosters/{id}/corrections", "post", data));

// ── Jadwal Saya (self-service, no permission key: the API scopes it to the token account) ──
export const scheduleMineFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/schedule", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/schedule", "get", data));
