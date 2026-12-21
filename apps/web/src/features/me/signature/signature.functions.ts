// Server functions of the signature of the signed-in user (ADR 0033 §1, §5). The upload is a server route
// (`app/api/files/signature.ts`).
import { createServerFn } from "@tanstack/react-start";
import { apiInput } from "@/lib/bff-input";
import { bffCall } from "@/lib/session-context.server";
import { requireSessionMiddleware } from "@/lib/session.middleware";

export const signatureGetFn = createServerFn({ method: "GET" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/signature", "get">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/signature", "get", data));

export const signatureDeleteFn = createServerFn({ method: "POST" })
  .middleware([requireSessionMiddleware])
  .validator(apiInput<"/api/app/me/signature", "delete">())
  .handler(({ data, context }) => bffCall(context, "/api/app/me/signature", "delete", data));
