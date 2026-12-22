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
};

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

/** The headers for every answer. */
export function securityHeaders(options: CspOptions): Record<string, string> {
  return {
    "Content-Security-Policy": buildCsp(options),
    "X-Content-Type-Options": "nosniff",
    "Referrer-Policy": "strict-origin-when-cross-origin",
  };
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

/** Sets every security header through `setHeader` (`setResponseHeader` of the Start server, or `Headers.set`). */
export function applySecurityHeaders(setHeader: (name: string, value: string) => void, options: CspOptions): void {
  for (const [name, value] of Object.entries(securityHeaders(options))) setHeader(name, value);
}
