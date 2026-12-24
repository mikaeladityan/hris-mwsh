// Server functions of the user feature (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { mapBffData, toIssuedLink } from "@/lib/account-link";
import { bffCall, serverEnv } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const userListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users", "get", data));

export const userDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}", "get", data));

export const userRoleOptionsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/role-options", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/role-options", "get", data));

export const userCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users", "post", data));

export const userUpdateProfileFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/profile", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/profile", "patch", data));

export const userChangeRoleFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/role", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/role", "patch", data));

export const userChangeStatusFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/status", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/status", "patch", data));

export const userResetPasswordFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/reset-password", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/reset-password", "post", data));

// The BFF swaps the raw token for the link text from `APP_ORIGIN` (AA-BR13), as the employee functions do.
export const userAccessLinkIssueFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/access-link", "post">())
  .handler(async ({ data, context }) =>
    mapBffData(await bffCall(context, "/api/app/users/{id}/access-link", "post", data), (issued) =>
      toIssuedLink(serverEnv().appOrigin, issued),
    ),
  );

export const userAccessLinkVoidFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/access-link", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/access-link", "delete", data));

export const userSetUsernameFn =createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/username", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/username", "post", data));

export const userHardDeleteFn =createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/users/{id}/hard", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/users/{id}/hard", "delete", data));
