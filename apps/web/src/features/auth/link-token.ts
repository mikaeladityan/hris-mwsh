// The token of an account link is in the URL fragment `#t=<token>` (AA-BR9). The server never receives a fragment, so
// no access log, proxy, or Referer header holds it. Isomorphic and pure: the page passes `location.hash`.

const TOKEN_FRAGMENT = /^#t=([A-Za-z0-9_-]{43})$/;

/** The 43-character token of the fragment, or null for a missing or malformed fragment. */
export function parseLinkToken(hash: string): string | null {
  return TOKEN_FRAGMENT.exec(hash)?.[1] ?? null;
}
