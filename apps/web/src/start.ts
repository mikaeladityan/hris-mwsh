import { createCsrfMiddleware, createMiddleware, createStart } from "@tanstack/react-start";
import { getRequest, setResponseHeader } from "@tanstack/react-start/server";
import { readServerEnv } from "@/lib/app-env";
import { applySecurityHeaders, newCspNonce, stampSecurityHeaders } from "@/lib/csp";
import { rememberCspNonce } from "@/lib/csp-nonce";
import { csrfMiddlewareOptions } from "@/lib/csrf";

// ADR 0033 §4: the CSRF check runs on every request to the server, so it covers each server function URL (also a
// direct call by URL, AC6) and each server route. It checks `Sec-Fetch-Site`, then an exact `Origin` (BR5, X1).
const csrf = createCsrfMiddleware(csrfMiddlewareOptions(() => readServerEnv(process.env).appOrigin));

// X6, BR16: one place sets the CSP, `X-Content-Type-Options`, and `Referrer-Policy` on every answer: pages, server
// functions, and server routes. It runs first, so a refused request (CSRF 403) carries them too. The nonce of the
// request goes to the router through `rememberCspNonce`.
const securityHeaders = createMiddleware({ type: "request" }).server(async ({ next }) => {
  const options = { nonce: newCspNonce(), production: process.env.NODE_ENV === "production" };
  rememberCspNonce(getRequest(), options.nonce);
  applySecurityHeaders(setResponseHeader, options);
  const result = await next();
  // A response that a later middleware builds itself (the CSRF 403) does not carry the headers above.
  stampSecurityHeaders(result.response, options);
  return result;
});

export const startInstance = createStart(() => ({
  requestMiddleware: [securityHeaders, csrf],
}));
