// Server functions of the organization feature (ADR 0033 §1, §5). One per endpoint of `organization/api.md`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const organizationListAssignmentsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/employees/{id}/assignments", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/employees/{id}/assignments", "get", data));

export const organizationCreateAssignmentFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/employees/{id}/assignments", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/employees/{id}/assignments", "post", data));

export const organizationCancelAssignmentFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/assignments/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/assignments/{id}/cancel", "post", data));

export const organizationListContractsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/employees/{id}/contracts", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/employees/{id}/contracts", "get", data));

export const organizationCreateContractFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/employees/{id}/contracts", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/employees/{id}/contracts", "post", data));

export const organizationCancelContractFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/contracts/{id}/cancel", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/contracts/{id}/cancel", "post", data));

export const organizationListExpiringContractsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/contracts/expiring", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/contracts/expiring", "get", data));

export const organizationLookupContractTypesFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/lookups/contract-types", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/lookups/contract-types", "get", data));

export const organizationCreateContractTypeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/contract-types", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/contract-types", "post", data));

export const organizationUpdateContractTypeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/contract-types/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/contract-types/{id}", "patch", data));

export const organizationDeleteContractTypeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/contract-types/{id}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/contract-types/{id}", "delete", data));

export const organizationLookupDivisionsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/lookups/divisions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/lookups/divisions", "get", data));

export const organizationLookupPositionsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/organization/lookups/positions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/organization/lookups/positions", "get", data));
