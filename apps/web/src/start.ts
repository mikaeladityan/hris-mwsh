import { createCsrfMiddleware, createMiddleware, createStart } from "@tanstack/react-start";
import { getRequest, setResponseHeader } from "@tanstack/react-start/server";
import { readServerEnv } from "@/lib/app-env";
import { withSecurityHeaders } from "@/lib/csp";
import { rememberCspNonce } from "@/lib/csp-nonce";
import { csrfMiddlewareOptions } from "@/lib/csrf";

// ADR 0033 §4: the CSRF check runs on every request to the server, so it covers each server function URL (also a
// direct call by URL, AC6) and each server route. It checks `Sec-Fetch-Site`, then an exact `Origin` (BR5, X1).
const csrf = createCsrfMiddleware(csrfMiddlewareOptions(() => readServerEnv(process.env).appOrigin));

// X6, BR16: one place sets the CSP, `X-Content-Type-Options`, and `Referrer-Policy` on every answer: pages, server
// functions, and server routes. It runs first, so a refused request (CSRF 403) carries them too. The nonce of the
// request goes to the router through `rememberCspNonce`.
// The logic is `withSecurityHeaders` (tested there). A response that a later middleware builds itself (the CSRF 403) does
// not carry the first headers, and the route header of `/aktivasi` would replace them, so the finished answer is stamped.
const securityHeaders = createMiddleware({ type: "request" }).server(({ next }) =>
  withSecurityHeaders({
    request: getRequest(),
    setHeader: setResponseHeader,
    remember: rememberCspNonce,
    production: process.env.NODE_ENV === "production",
    next,
  }),
);

export const startInstance = createStart(() => ({
  requestMiddleware: [securityHeaders, csrf],
}));
