# 0033 Web app as a BFF with a Redis session

Status: Accepted (2026-12-21; proposed 2026-12-21, branch `refactor/be-golang-bff`). It changes the frontend part of ADR 0001.
Plan: `docs/plans/2026-12-21-be-golang-bff.md`.

## Context

Today browser code calls the API, keeps the access token in memory, and keeps the refresh token in an
httpOnly cookie (ADR 0001 → Consequences). The user chose a BFF (request), a Redis session (Q4),
server functions per feature (design Q3), and SSR for the shell (Q11). RFC 10017 §6.1 describes the
BFF pattern; OWASP gives the cookie, session, and CSRF practice (plan → Discovery → Research).

## Decision

```mermaid
flowchart LR
    browser["Browser<br/>cookie __Host-hris_session (ID only)"] -->|"server function / server route<br/>CSRF + session check"| bff["TanStack Start BFF<br/>(Nitro on Bun)"]
    bff -->|"session by ID hash"| redis[("Redis")]
    bff -->|"Bearer + BFF secret + client IP<br/>127.0.0.1"| api["Go API"]
    api --> pg[("PostgreSQL")]
    api --> redis
    worker["Go worker (River)"] --> pg
```

```mermaid
sequenceDiagram
    participant B as Browser
    participant F as BFF server function
    participant R as Redis
    participant A as Go API
    B->>F: POST /_serverFn/<id> (cookie)
    F->>F: CSRF check (Sec-Fetch-Site, Origin)
    F->>R: GET session by sha256(ID)
    alt no session
        F-->>B: 401
    else access token near expiry
        F->>R: SET NX refresh lock
        F->>A: POST /api/auth/refresh
        A-->>F: new tokens
        F->>R: store tokens, release lock
    end
    F->>A: call with Bearer, BFF secret, client IP
    A-->>F: envelope
    F-->>B: typed result
```

1. **Only the BFF calls the API.** Every `apps/web/src/features/<module>/*.service.ts` calls a
   `createServerFn` of its feature. The server function reads the session, calls the Go API through
   the typed wrapper `apps/web/src/lib/api.server.ts`, and returns the typed result. No generic
   `/api/*` proxy exists, so the BFF cannot forward an unlisted path (BR6).
2. **Session.** The cookie `__Host-hris_session` holds only a random ID of 256 bits from a CSPRNG
   (BR12). Attributes: `Secure`, `HttpOnly`, `Path=/`, no `Domain`, `SameSite=Lax`. Lax keeps a signed-in
   user signed in when a link from mail or chat opens HRIS; the CSRF check of item 4 covers the gap that
   RFC 10017 §6.1.3.2 closes with `Strict`.
3. **Store.** Redis key `hris:bff:session:<sha256 of ID>` holds the access token, the refresh token,
   their expiry, and the act-as state. The key TTL equals the refresh token expiry. Only the hash of the
   ID is a key, so a Redis dump does not give a usable cookie.
4. **CSRF.** The web app gets `src/start.ts` with `createCsrfMiddleware()` in its `requestMiddleware`,
   so the check runs on every request to the server: each server function URL (also a direct call
   by URL, AC6) and each server route, files included. It checks `Sec-Fetch-Site` first, then an
   exact `Origin` match, and refuses a request with neither (BR5, X1). A state-changing server function
   uses `method: 'POST'`; a `GET` server function only reads.
5. **Session check per call.** Each server function runs one `requireSession` middleware; a route
   guard is UX only (BR4).
6. **Refresh.** When the access token is near expiry, the server function refreshes it under a Redis
   lock per session (`SET NX`, short TTL). A second call waits and reads the new tokens (ASSUMPTION A1).
7. **Rotation and logout.** Sign-in, act-as start, and act-as end create a new ID and delete the old
   key. Logout runs in this order:
   1. The BFF calls the API logout with the refresh token of the session. The API revokes the whole
      refresh family under the account session lock, as today (`apps/api/src/modules/auth/auth.service.ts:316-327`).
      By ADR 0010 every access token of a dead family then answers 401, so a token copied out of Redis
      also stops working.
   2. The BFF deletes the Redis key and clears the cookie, also when step 1 fails. A copied cookie then
      finds no session and gets 401 (BR8, AC9).
   3. When step 1 fails, the BFF logs a warning with the account ID and no token. The tokens are no longer
      reachable through the BFF, and the family ends at its refresh expiry.
8. **Calls to the API.** The wrapper adds `Authorization: Bearer`, the shared secret header, and the
   client IP header (ASSUMPTION A2). The client IP is the socket address of the request, or the last
   address that a configured trusted proxy added (MDN `X-Forwarded-For`).
   Known limit (2026-12-21, QA Q4, accepted by the user): under `vite dev` the Nitro plugin reaches the
   server entry through an internal hop on `127.0.0.1` with no forwarding header. The BFF then sends `127.0.0.1`.
   The production build sends the client address.
9. **SSR.** The `(application)` shell and the sign-in route render on the server; the guard reads the
   session there (BR16). A response with user data sends `Cache-Control: private, no-store`.
10. **Files.** One server route per file action (avatar, signature) checks the session and CSRF, applies
    today's size and type limits, and streams the body to the API.
11. **Browser state.** No token reaches browser code: the jotai `accessTokenAtom`, the refresh bootstrap,
    and the refresh-on-401 logic of `apiFetch` leave (BR2).

## Consequences

- `apps/web` gets a Redis client (`ioredis`, the version `apps/api` pins today) and the BFF secret in its
  server env.
- Every `*.service.ts` changes from `apiFetch` to a server function; hooks and components keep their
  query keys and shapes.
- XSS can still act through the BFF in the user's name (RFC 10017 §5.1.4). CSP and output escaping stay
  required.

## Revisit when

- A second web app (for example an admin app) needs its own origin and cookie.
- The API moves to another host; then the shared secret becomes mTLS or a signed token.
