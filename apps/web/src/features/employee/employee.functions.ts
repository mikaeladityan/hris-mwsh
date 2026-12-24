// Server functions of the employee feature (ADR 0033 §1, §5). One per endpoint of `employee/api.md`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { mapBffData, toBulkLinks, toIssuedLink } from "@/lib/account-link";
import { bffCall, serverEnv } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const employeeListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees", "get", data));

export const employeeCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees", "post", data));

export const employeeDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}", "get", data));

export const employeeUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}", "patch", data));

export const employeeChangeStatusFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}/status", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}/status", "post", data));

export const employeeReactivateAccountFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}/account/reactivate", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}/account/reactivate", "post", data));

export const employeeSensitiveFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}/sensitive", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}/sensitive", "get", data));

export const employeeSetAccountEmailFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}/account/email", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}/account/email", "post", data));

export const employeeStatusHistoryFn =createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}/status-history", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}/status-history", "get", data));

// ── Account links (AA-BR13). The API answers with a raw token. The BFF swaps it for the link text from `APP_ORIGIN`,
// so the browser never holds a token and builds no URL. A state-changing function is POST (CSRF, `start.ts`). ──

export const employeeAccountLinkIssueFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}/account-link", "post">())
  .handler(async ({ data, context }) =>
    mapBffData(await bffCall(context, "/api/app/employee/employees/{id}/account-link", "post", data), (issued) =>
      toIssuedLink(serverEnv().appOrigin, issued),
    ),
  );

export const employeeAccountLinkVoidFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/{id}/account-link", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/{id}/account-link", "delete", data));

export const employeeAccountLinkBulkFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/account-links/bulk", "post">())
  .handler(async ({ data, context }) =>
    mapBffData(await bffCall(context, "/api/app/employee/account-links/bulk", "post", data), (bulk) =>
      toBulkLinks(serverEnv().appOrigin, bulk),
    ),
  );

/** Advisory and write-free, but a POST because it carries up to 200 ids. */
export const employeeAccountLinkPreviewFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/account-links/preview", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/account-links/preview", "post", data));

export const employeeSelectionFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/employees/selection", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/employees/selection", "get", data));

export const employeeFormConfigFn =createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/form-config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/form-config", "get", data));
