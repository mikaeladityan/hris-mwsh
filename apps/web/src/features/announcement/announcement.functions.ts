// Server functions of the announcement feature, HR side (ADR 0033 §1, §5). One per endpoint of `announcement/api.md` #1-#16.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const announcementListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/announcement/announcements", "get", data));

export const announcementCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/announcement/announcements", "post", data));

export const announcementDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/announcement/announcements/{id}", "get", data));

export const announcementVersionFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}", "get", data),
  );

export const announcementUpdateVersionFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}", "patch">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}", "patch", data),
  );

export const announcementDeleteVersionFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}", "delete">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}", "delete", data),
  );

export const announcementCreateCorrectionFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/announcement/announcements/{id}/versions", "post", data));

export const announcementPublishFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}/publish", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}/publish", "post", data),
  );

export const announcementScheduleFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}/schedule", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}/schedule", "post", data),
  );

export const announcementCancelScheduleFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}/cancel-schedule", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}/cancel-schedule", "post", data),
  );

export const announcementExpireFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}/expire", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}/expire", "post", data),
  );

export const announcementArchiveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}/archive", "post">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}/archive", "post", data),
  );

export const announcementRecipientsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/announcements/{id}/versions/{number}/recipients", "get">())
  .handler(({ data, context }) =>
    bffCall(context, "/api/app/announcement/announcements/{id}/versions/{number}/recipients", "get", data),
  );

export const announcementAudienceCountFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/audience-count", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/announcement/audience-count", "get", data));

export const announcementEmployeeLookupFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/employee-lookup", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/announcement/employee-lookup", "get", data));

export const announcementFormConfigFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/announcement/form-config", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/announcement/form-config", "get", data));
