// Server functions of act-as (ADR 0033 §3, §7, ADR 0007). The act-as token never reaches the browser: start, resume,
// and end change the Redis session and rotate the session ID (AC14). Status and targets use the own token (A1).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { closeActAs, openActAs } from "@/lib/session-call.server";
import { bffCall, sessionCallDeps } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

const startInput = (data: { targetAccountId: string }): { targetAccountId: string } => {
  if (typeof data?.targetAccountId !== "string" || !GUID.test(data.targetAccountId)) {
    throw new Error("Invalid target account id");
  }
  return { targetAccountId: data.targetAccountId };
};

export const actAsStatusFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/act-as", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/act-as", "get", { ...data, tokenKind: "own" }));

export const actAsTargetsFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/act-as/targets", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/act-as/targets", "get", { ...data, tokenKind: "own" }));

export const actAsStartFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(startInput)
  .handler(({ data, context }) =>
    openActAs(sessionCallDeps(), context, { kind: "start", targetAccountId: data.targetAccountId }),
  );

export const actAsResumeFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .handler(({ context }) => openActAs(sessionCallDeps(), context, { kind: "resume" }));

export const actAsEndFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .handler(({ context }) => closeActAs(sessionCallDeps(), context));
