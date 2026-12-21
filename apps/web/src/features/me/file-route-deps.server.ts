// Wires the deps of the file routes to the Redis session, the cookie, and the API client (ADR 0033 §10).
import { serverEnv, resolveSessionContext, sessionCallDeps } from "@/lib/session-context.server";
import type { FileRouteDeps } from "./file-route.server";

export const fileRouteDeps = (): FileRouteDeps => ({
  allowedOrigin: serverEnv().appOrigin,
  resolveContext: resolveSessionContext,
  callDeps: sessionCallDeps(),
});
