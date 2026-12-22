// Server functions of the Settings pending changes (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const approvalListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/changes", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/changes", "get", data));

export const approvalDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/changes/{changeId}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/changes/{changeId}", "get", data));

// A wrong password answers 401 for a refused business action: the session stays (`keepSessionOn401`).
export const approvalApproveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/changes/{changeId}/approve", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/settings/changes/{changeId}/approve", "post", { ...data, keepSessionOn401: true }),
  );

export const approvalRejectFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/settings/changes/{changeId}/reject", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/settings/changes/{changeId}/reject", "post", data));
