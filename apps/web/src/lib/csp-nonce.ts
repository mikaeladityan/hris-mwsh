import { createIsomorphicFn } from "@tanstack/react-start";
import { getRequest } from "@tanstack/react-start/server";

// The nonce of a request: the request middleware of `start.ts` makes it, the CSP header carries it, and the router gives
// it to the inline scripts of TanStack Start (`router.options.ssr.nonce`). The key is the `Request` object of the
// server context, as in `store.ts`. The browser reads the nonce from `<meta property="csp-nonce">` by itself.
const nonces = new WeakMap<Request, string>();

/** Server only. Called by the request middleware before the router is made. */
export function rememberCspNonce(request: Request, nonce: string): void {
  nonces.set(request, nonce);
}

/** The nonce of the current server request, or `undefined` in the browser and outside a request. */
export const requestCspNonce = createIsomorphicFn()
  .client((): string | undefined => undefined)
  .server((): string | undefined => {
    try {
      return nonces.get(getRequest());
    } catch {
      return undefined;
    }
  });
