// Server functions of the employee feature (ADR 0033 §1, §5). One per endpoint of `employee/api.md`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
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

export const employeeFormConfigFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/employee/form-config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/employee/form-config", "get", data));
