// Server functions of the assignment import (ADR 0033 §1, §5): config, execute, and status of `schedule/api.md` → CSV import.
// The upload (preview) and the template are file routes: `app/api/files/schedule-assignment-import*.ts`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const assignmentImportConfigFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/assignments/import/config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/assignments/import/config", "get", data));

export const assignmentImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/assignments/import/execute", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/assignments/import/execute", "post", data));

export const assignmentImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/schedule/assignments/import/status/{import_id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/schedule/assignments/import/status/{import_id}", "get", data));
