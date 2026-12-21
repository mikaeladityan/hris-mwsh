# Auth Implementation — Tokens, Middleware, Actor

```
apps/api/src/
├─ lib/paseto.ts              # encryptAccess/decryptAccess, encryptRefresh/decryptRefresh, newJti, newFamilyId
├─ lib/password.ts            # hashPassword, verifyPassword
├─ lib/permissions.ts         # export * from "@hris/shared/rbac/permissions"
├─ lib/validator.ts           # hasPerm(c, key) for field gating
├─ lib/rbac/                  # locks.ts, role-assignment.ts, division-tree.ts, role-name.ts, slug.ts
├─ middleware/auth.ts         # authenticate
├─ middleware/active.ts       # requireActive
├─ middleware/permission.ts   # requirePerm, requireAnyPerm
├─ middleware/system.ts       # requireSystem
├─ middleware/origin.ts       # originGuard (cookie-based refresh and logout)
├─ middleware/integration-auth.ts, integration-scope.ts   # API-key clients
├─ modules/auth/              # login, refresh, logout, me
└─ types/index.ts             # RequestUser, IntegrationClientContext
```

## Tokens — `src/lib/paseto.ts`

PASETO **v3.local** (symmetric, encrypted) with `PASETO_LOCAL_KEY` (32 bytes as 64 hex
characters; `env.ts` refuses another format).

```ts
export type AccessClaims = { sub: string; role: string; perms: string[]; is_system: boolean; email: string; type: "access" };
export type RefreshClaims = { sub: string; jti: string; fid: string; type: "refresh" };

encryptAccess(claims)   // exp = now + ACCESS_TOKEN_TTL_SEC (default 900 s)
encryptRefresh(claims)  // exp = now + REFRESH_TOKEN_TTL_SEC (default 30 days)
decryptAccess(token)    // throws on a bad token, an expired token, or type ≠ "access"
```

- Login (`auth.service.ts`) reads the account's role: `role.permissions` and
  `role.position.is_system`, and puts them in the access token. Permissions therefore change only
  at the next refresh or login.
- Refresh tokens rotate: each refresh issues a new `jti` in the same family (`fid`); a reused
  `jti` revokes the family ("Refresh token reuse detected"). The refresh token travels in the
  body or the `REFRESH_COOKIE_NAME` cookie; cookie paths use `originGuard`.
- Login verifies the password against a dummy hash when the account does not exist, and returns
  "Invalid credentials" for every failure (S15).

## `authenticate` — `src/middleware/auth.ts`

```ts
export const authenticate: MiddlewareHandler<{ Variables: { user: RequestUser } }> = async (c, next) => {
    const authHeader = c.req.header("Authorization");
    if (!authHeader || !authHeader.startsWith("Bearer ")) throw new UnauthorizedError("Bearer token required");
    const token = authHeader.slice(7).trim();
    if (!token) throw new UnauthorizedError("Empty bearer token");
    try {
        const claims = await decryptAccess(token);
        c.set("user", { id: claims.sub, role: claims.role, perms: claims.perms, is_system: claims.is_system, email: claims.email });
    } catch {
        throw new UnauthorizedError("Invalid or expired access token");
    }
    await next();
};
```

Applied once in `app.routes.ts` (with `requireActive`) and in `rbac.route.ts`. `GET /api/auth/me`
uses it directly.

## `requireActive` — `src/middleware/active.ts`

Reads `account.status` by `c.get("user").id` on every request: missing → 401, not `ACTIVE` → 403
"Account is not active". A suspended user loses access at once, even with a valid token.

## `requirePerm`, `requireAnyPerm` — `src/middleware/permission.ts`

```ts
export const requirePerm = (key: PermissionKey) => async (c, next) => {
    const user = c.get("user");
    if (user?.is_system) { await next(); return; }      // system positions bypass every key
    if (!user?.perms?.includes(key)) throw new ForbiddenError(`Permission required: ${key}`);
    await next();
};
export const requireAnyPerm = (...keys: PermissionKey[]) => /* passes on any one key, or is_system */;
```

`requireSystem` (`src/middleware/system.ts`) allows only `is_system` users (403 "Akses terbatas
untuk Developer atau System position").

## The actor in a handler

```ts
type RequestUser = { id: string; role: string; perms: string[]; email: string; is_system: boolean };

const user = c.get("user") as RequestUser;
await service.create(body, user.email);                     // actorEmail for updated_by, created_by
await service.reverse(slug, body, { id: user.id, email: user.email });   // when the service needs the id (idempotency scope, self-checks)
```

- Never trust an actor id or email from the body or the path (S10).
- Security-relevant decisions that must see the current access (role assignment, permission
  grants) re-read the actor from the database inside the transaction, never from token claims
  (`readActorAccess` in `src/lib/rbac/role-assignment.ts`).

## Field gating — `hasPerm(c, key)`

```ts
// src/modules/application/inventory/fg/fg.controller.ts
const canSeeForecast = hasPerm(c, PERMISSIONS.inventory.fgForecastRead);
return sendSuccess(c, { ...data, items: data.items.map((i) => (canSeeForecast ? i : stripForecast(i))) }, 200);
```

It mirrors `requirePerm` (is_system → true) and reads `user.perms`, never `user.permissions`.

## Integration clients — `/api/integration/v1`

`authenticateIntegration` verifies the API key from the Bearer header and sets
`c.get("integrationClient")` (`{ id, code, scopes, keyId }`). `requireScope(scope)` returns 403
`INTEGRATION_FORBIDDEN_SCOPE` when the client lacks the scope. A per-client rate limiter follows
the authentication. Clients and keys are managed under `/api/app/integration-clients` with
`system:integration:read|manage`.

## Rate limits (S15)

Rules and limiter list: `../../backend-dev-flow/references/rules/security.md` → S15.
