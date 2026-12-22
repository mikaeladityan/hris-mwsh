// Wires the deps of the employee import file routes to the Redis session, the cookie, and the API client (ADR 0033 §10).
import { rawSessionCallDeps, resolveSessionContext, serverEnv, sessionCallDeps } from "@/lib/session-context.server";
import type { ImportFileRouteDeps } from "./import-file-route.server";

export const importFileRouteDeps = (): ImportFileRouteDeps => ({
  allowedOrigin: serverEnv().appOrigin,
  resolveContext: resolveSessionContext,
  callDeps: sessionCallDeps(),
  rawCallDeps: rawSessionCallDeps(),
});
