// CSRF check of ADR 0033 §4 (BR5, X1). One decision function; `start.ts` feeds it to `createCsrfMiddleware`.
// Order (RFC 10017 §6.1.3.3, OWASP): `Sec-Fetch-Site` first, then an exact `Origin` match. A request with neither
// is refused. `Referer` is not a fallback.

const SAFE_METHODS = new Set(["GET", "HEAD", "OPTIONS"]);

/** A safe method only reads. A cross-site link to a page must open it with the session (SameSite=Lax, ADR 0033 §2). */
export const isSafeMethod = (method: string): boolean => SAFE_METHODS.has(method.toUpperCase());

/** True when the request may run. `allowedOrigin` is the public origin of this app, without a trailing slash. */
export function isCsrfAllowed(request: Request, allowedOrigin: string): boolean {
  if (isSafeMethod(request.method)) return true;

  const fetchSite = request.headers.get("Sec-Fetch-Site");
  if (fetchSite !== null) return fetchSite === "same-origin";

  const origin = request.headers.get("Origin");
  if (origin !== null) return origin === allowedOrigin;

  return false;
}

/**
 * Options for `createCsrfMiddleware`. Every decision goes through `isCsrfAllowed`, so the library defaults
 * (Referer fallback, request URL origin behind a proxy) never apply.
 */
export function csrfMiddlewareOptions(getAllowedOrigin: () => string) {
  return {
    filter: ({ request }: { request: Request }) => !isSafeMethod(request.method),
    secFetchSite: (_value: string, ctx: { request: Request }) => isCsrfAllowed(ctx.request, getAllowedOrigin()),
    origin: (_value: string, ctx: { request: Request }) => isCsrfAllowed(ctx.request, getAllowedOrigin()),
    referer: false as const,
    allowRequestsWithoutOriginCheck: false,
    failureResponse: () => new Response("Forbidden", { status: 403 }),
  };
}
