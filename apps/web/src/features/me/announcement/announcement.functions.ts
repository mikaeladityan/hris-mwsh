// Server functions of the own announcements of the signed-in account (self-service, ADR 0033).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const ownAnnouncementListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/announcements", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/announcements", "get", data));

export const ownAnnouncementDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/announcements/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/announcements/{id}", "get", data));

export const ownAnnouncementAcknowledgeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/announcements/{id}/acknowledgements", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/announcements/{id}/acknowledgements", "post", data));
