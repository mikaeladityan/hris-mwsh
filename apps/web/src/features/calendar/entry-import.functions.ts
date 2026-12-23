// Server functions of the entry import (ADR 0033 §1, §5): endpoints 20, 23, and 24 of `docs/modules/calendar/api.md`.
// The upload (endpoint 22) and the template (endpoint 19 of the pair) are file routes: `app/api/files/calendar-import*.ts`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const entryImportConfigFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/import/entries/config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/import/entries/config", "get", data));

export const entryImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/import/entries/execute", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/import/entries/execute", "post", data));

export const entryImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/import/entries/status/{import_id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/import/entries/status/{import_id}", "get", data));
