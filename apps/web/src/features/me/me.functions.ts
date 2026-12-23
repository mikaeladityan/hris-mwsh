// Server functions of the profile of the signed-in user (ADR 0033 §1, §5). The photo upload is a server route
// (`app/api/files/avatar.ts`); the delete is a server function.
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { changePasswordAsSession } from "@/lib/session-call.server";
import { bffCall, sessionCallDeps } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const meProfileFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me", "get", data));

export const meUpdateProfileFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me", "patch">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me", "patch", data));

export const meChangePasswordFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/password", "patch">())
  // A 401 here means "current password is incorrect": the session stays (T21 finding 1). The API answers the NEW session of
  // this device (SP-BR10): the BFF stores it and rotates the cookie, and the browser gets no token.
  .handler(({ data, context }) => changePasswordAsSession(sessionCallDeps(), context, data.body));

export const meSetUsernameFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/username", "put">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/username", "put", data));

export const mePhotoDeleteFn =createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/photo", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/photo", "delete", data));
