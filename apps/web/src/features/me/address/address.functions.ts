// Server functions of the addresses of the signed-in user (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const addressListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/addresses", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/addresses", "get", data));

export const addressCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/addresses", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/addresses", "post", data));

export const addressUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/addresses/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/addresses/{id}", "patch", data));

export const addressRemoveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/addresses/{id}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/addresses/{id}", "delete", data));

export const addressSetDefaultFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/addresses/{id}/default", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/addresses/{id}/default", "patch", data));
