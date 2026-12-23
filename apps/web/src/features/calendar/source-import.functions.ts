// Server functions of the source import (ADR 0033 §1, §5): endpoints 20, 27, and 28 of `docs/modules/calendar/api.md` for the
// source type (config, execute, status). The upload and the template are file routes: `app/api/files/calendar-source-*.ts`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const sourceImportConfigFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/import/source/config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/import/source/config", "get", data));

export const sourceImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/import/source/execute", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/import/source/execute", "post", data));

export const sourceImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/calendar/import/source/status/{import_id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/calendar/import/source/status/{import_id}", "get", data));
