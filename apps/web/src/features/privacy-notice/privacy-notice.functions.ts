// Server functions of the Privacy notice feature (ADR 0033 §1, §5). Endpoints 1 to 10 of `docs/modules/privacy-notice/api.md`.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const privacyNoticeListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions", "get", data));

export const privacyNoticeCreateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions", "post", data));

export const privacyNoticeDetailFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions/{id}", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions/{id}", "get", data));

export const privacyNoticeUpdateFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions/{id}", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions/{id}", "patch", data));

export const privacyNoticeDeleteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions/{id}", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions/{id}", "delete", data));

export const privacyNoticeSubmitFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions/{id}/submit", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions/{id}/submit", "post", data));

export const privacyNoticeApproveFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions/{id}/steps/approve", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions/{id}/steps/approve", "post", data));

export const privacyNoticeRejectFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/privacy-notice/versions/{id}/steps/reject", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/privacy-notice/versions/{id}/steps/reject", "post", data));

export const mePrivacyNoticeFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/privacy-notice", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/privacy-notice", "get", data));

export const mePrivacyNoticeAcknowledgeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/privacy-notice/acknowledgements", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/privacy-notice/acknowledgements", "post", data));
