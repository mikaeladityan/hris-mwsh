// Server functions of the Data Master import (ADR 0033 §1). The preview and the template go through the file route.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const settingsImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/master-data/import/{list}/execute", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/master-data/import/{list}/execute", "post", data),
  );

export const settingsImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/master-data/import/{list}/status/{import_id}", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/master-data/import/{list}/status/{import_id}", "get", data),
  );
