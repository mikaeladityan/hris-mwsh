import { createCsrfMiddleware, createStart } from "@tanstack/react-start";
import { readServerEnv } from "@/lib/app-env";
import { csrfMiddlewareOptions } from "@/lib/csrf";

// ADR 0033 §4: the CSRF check runs on every request to the server, so it covers each server function URL (also a
// direct call by URL, AC6) and each server route. It checks `Sec-Fetch-Site`, then an exact `Origin` (BR5, X1).
const csrf = createCsrfMiddleware(csrfMiddlewareOptions(() => readServerEnv(process.env).appOrigin));

export const startInstance = createStart(() => ({
  requestMiddleware: [csrf],
}));
