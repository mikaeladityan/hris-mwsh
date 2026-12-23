// Server functions of the contract type import (ADR 0033 §1). The preview and the template go through the file route.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const contractTypeImportExecuteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/contract-types/import/execute", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/organization/contract-types/import/execute", "post", data),
  );

export const contractTypeImportStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/contract-types/import/status/{import_id}", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/organization/contract-types/import/status/{import_id}", "get", data),
  );
