// Security response headers of the web app (X6, BR16, RFC 10017 §5.1.4). A BFF does not stop XSS, so a CSP stays required.
// One place sets them on every answer (`start.ts`): HTML pages, server functions, and server routes. No framework import.
import { randomBytes } from "node:crypto";

/** 128 bits from the CSPRNG, base64. A new value per request. */
export const newCspNonce = (): string => randomBytes(16).toString("base64");

export type CspOptions = {
  /** Nonce of this request. Production only: it allows the inline scripts that TanStack Start writes. */
  nonce: string;
  /** False for the Vite dev server: HMR needs a relaxed `script-src` and a WebSocket. */
  production: boolean;
  /** Path of the request. A path of an account link page gets `Referrer-Policy: no-referrer` and `Cache-Control: no-store`. */
  pathname?: string;
};

/** The public page of an account link (AA-BR9, AA-AC26). The link is in its URL fragment: no Referer and no cache. */
const LINK_PAGE_PATHS = new Set(["/aktivasi"]);

const isLinkPage = (pathname: string | undefined): boolean =>
  pathname !== undefined && LINK_PAGE_PATHS.has(pathname.length > 1 ? pathname.replace(/\/+$/, "") : pathname);

/**
 * - `default-src 'self'`, `base-uri 'self'`, `form-action 'self'`, `frame-ancestors 'none'`, `object-src 'none'`.
 * - `script-src` in production: `'self'` and the nonce of the request. No `'unsafe-inline'`, no `'unsafe-eval'`.
 * - `script-src` in development only: `'self' 'unsafe-inline' 'unsafe-eval'` (the React refresh preamble and Vite HMR
 *   write inline code; a nonce would make the browser ignore `'unsafe-inline'`), and `connect-src` adds `ws:` and `wss:`.
 * - `style-src 'self' 'unsafe-inline'`: Radix and Tailwind set inline styles.
 * - `img-src 'self' data: blob: https:`: the profile photo URL comes from the API and its storage host is a deploy setting.
 * - `font-src 'self' data:`: Poppins is bundled (`@fontsource`).
 * - `worker-src 'self'`: the Web Push service worker `/sw.js` only (BR47).
 */
export function buildCsp({ nonce, production }: CspOptions): string {
  const script = production ? `'self' 'nonce-${nonce}'` : "'self' 'unsafe-inline' 'unsafe-eval'";
  const connect = production ? "'self'" : "'self' ws: wss:";
  return [
    "default-src 'self'",
    `script-src ${script}`,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob: https:",
    "font-src 'self' data:",
    `connect-src ${connect}`,
    // The Web Push service worker is the same-origin file `/sw.js`. `default-src` would cover it; the explicit
    // directive keeps it allowed if `default-src` ever tightens, and allows no blob: or other origin.
    "worker-src 'self'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
    "object-src 'none'",
  ].join("; ");
}

/** The headers for every answer. The route header of a page does not reach the final answer: this is the one place. */
export function securityHeaders(options: CspOptions): Record<string, string> {
  const headers: Record<string, string> = {
    "Content-Security-Policy": buildCsp(options),
    "X-Content-Type-Options": "nosniff",
    "Referrer-Policy": "strict-origin-when-cross-origin",
  };
  if (isLinkPage(options.pathname)) {
    headers["Referrer-Policy"] = "no-referrer";
    headers["Cache-Control"] = "no-store";
  }
  return headers;
}

/**
 * Sets the headers on a finished answer. A `Response` that a middleware returns by itself (the CSRF 403) does not get the
 * headers of `setResponseHeader`, so the request middleware also sets them here. An answer with immutable headers is skipped.
 */
export function stampSecurityHeaders(response: Response, options: CspOptions): void {
  try {
    applySecurityHeaders((name, value) => response.headers.set(name, value), options);
  } catch {
    // Immutable headers (`Response.error()`, a redirect from `fetch`): the `setResponseHeader` copy applies.
  }
}

/**
 * The body of the request middleware of `start.ts`. The Start runtime gives `request`, `setHeader`, and `remember`; the
 * logic suite gives fakes, so a test reads the headers of the final answer. The headers go on twice: before `next` (for
 * the answer that the router builds) and on the finished answer (for a later middleware that builds its own, and for
 * the route header that would replace them).
 */
export async function withSecurityHeaders<T extends { response: Response }>({
  request,
  setHeader,
  remember,
  production,
  next,
}: {
  request: Request;
  setHeader: (name: string, value: string) => void;
  remember: (request: Request, nonce: string) => void;
  production: boolean;
  next: () => T | Promise<T>;
}): Promise<T> {
  const options = { nonce: newCspNonce(), production, pathname: new URL(request.url).pathname };
  remember(request, options.nonce);
  applySecurityHeaders(setHeader, options);
  const result = await next();
  stampSecurityHeaders(result.response, options);
  return result;
}

/** Sets every security header through `setHeader` (`setResponseHeader` of the Start server, or `Headers.set`). */
export function applySecurityHeaders(setHeader: (name: string, value: string) => void, options: CspOptions): void {
  for (const [name, value] of Object.entries(securityHeaders(options))) setHeader(name, value);
}
