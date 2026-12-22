// Server functions of the Web Push routes of the signed-in user (ADR 0033 §1, §5). The browser never calls the API.
// `requireSessionMiddleware` gives the effective token of the session; the API refuses register and delete in act-as.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const pushConfigFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/push/config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/push/config", "get", data));

// A state-changing server function uses POST so that the CSRF check runs; the API operation is PUT.
export const pushRegisterFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/push/subscriptions", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/push/subscriptions", "put", data));

export const pushStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/push/subscriptions/{endpoint_hash}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/push/subscriptions/{endpoint_hash}", "get", data));

export const pushRemoveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/push/subscriptions/{endpoint_hash}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/push/subscriptions/{endpoint_hash}", "delete", data));
