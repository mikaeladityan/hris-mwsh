// Server functions of the device list and the step-up (ADR 0033 §1, §5; api.md → New endpoints). The routes are self-service
// routes of the own account (S01, S05): no permission key. The browser sends no account ID. Under act-as the effective token is the
// act-as token, so the API answers 403 `ACT_AS_BLOCKED` (SP-BR22).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Only a session ID of the GUID shape reaches the API path. The API still answers 404 for another account (SP-AB6). */
const endInput = (data: { params?: { id?: unknown } }): { params: { id: string } } => {
  const id = data?.params?.id;
  if (typeof id !== "string" || !GUID.test(id)) throw new Error("Invalid session id");
  return { params: { id } };
};

export const sessionsListFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/sessions", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/sessions", "get", data));

export const sessionEndFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(endInput)
  .handler(({ data, context }) => bffCall(context, "/api/app/me/sessions/{id}", "delete", data));

export const sessionsEndOthersFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .handler(({ context }) => bffCall(context, "/api/app/me/sessions", "delete"));

// A 401 here means "wrong password": the session stays (SP-BR13, ui.md → Dialog errors).
export const reauthFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/reauth", "post">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/reauth", "post", { ...data, keepSessionOn401: true }));
