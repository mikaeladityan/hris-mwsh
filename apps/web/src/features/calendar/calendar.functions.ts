// Server functions of the Calendar feature (ADR 0033 §1, §5). Endpoints 1 to 17 of `docs/modules/calendar/api.md`.
// The CSV imports (endpoints 19 to 28) have their own server functions: `source-import.functions.ts` and `entry-import.functions.ts`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const calendarListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/calendars", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/calendars", "get", data));

export const calendarCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/calendars", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/calendars", "post", data));

export const calendarDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/calendars/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/calendars/{id}", "get", data));

export const calendarUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/calendars/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/calendars/{id}", "patch", data));

export const calendarEntriesFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/calendars/{id}/entries", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/calendars/{id}/entries", "get", data));

export const calendarAssignmentsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/calendars/{id}/assignments", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/calendars/{id}/assignments", "get", data));

export const calendarLinkLocationFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/location-assignments", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/location-assignments", "post", data));

export const calendarChangeListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/changes", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/changes", "get", data));

export const calendarChangeSubmitFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/changes", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/changes", "post", data));

export const calendarChangeDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/changes/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/changes/{id}", "get", data));

export const calendarChangeApproveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/changes/{id}/approve", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/changes/{id}/approve", "post", data));

export const calendarChangeRejectFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/changes/{id}/reject", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/changes/{id}/reject", "post", data));

export const calendarChangeCancelFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/changes/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/changes/{id}/cancel", "post", data));

export const calendarSourceStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/source/status", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/source/status", "get", data));

export const calendarSourceRunListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/source/runs", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/source/runs", "get", data));

export const calendarSourceRunStartFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/source/runs", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/source/runs", "post", data));

export const calendarSourceDayListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/source/days", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/source/days", "get", data));
