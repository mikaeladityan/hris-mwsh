// Server functions of the notifications of the signed-in user (ADR 0033 §1, §5).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const notificationListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/notifications", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/notifications", "get", data));

export const notificationUnreadCountFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/notifications/unread-count", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/notifications/unread-count", "get", data));

export const notificationMarkReadFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/notifications/{slug}/read", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/notifications/{slug}/read", "post", data));
