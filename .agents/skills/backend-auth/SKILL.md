---
name: backend-auth
description: 'Backend authentication and RBAC in the Go API: PASETO tokens, Authenticate and RequirePerm on routes, the permission catalog, divisions, positions, roles, the S2-F2 subset rule, scope and IDOR checks, and 401/403 tests. Use when you add a permission key, gate an endpoint, or touch tokens; "tambah permission", "kenapa 403".'
---

# Authentication and Authorization

Rules: S01 (explicit permission check on every route, with the `me/` exception below), S05 (scope
checks), S14 (separation of duties), T02 (401/403 tests). Code walk: `references/implementation.md`.
Permission catalog, roles, and known gaps: `references/rbac.md`. Test tokens:
`../backend-testing/references/http-helpers.md`. The Go API is the security boundary. The web
BFF holds the tokens and the browser never sees them (ADR 0033). UI gating is `frontend-auth`.

## How a request is authorized

```
BFF call: Authorization: Bearer <PASETO v3.local access token>
  → global chain (apps/api/internal/app/app.go): BFFCredential → ClientIP → Timeout → Sanitize → RateLimit → body limit
  → per route: Guard.Authenticate    bad / expired / revoked token → 401
                                     valid → auth.WithUser(ctx, auth.User{...})
  → Guard.RequireActive              account missing → 401; status ≠ ACTIVE → 403
  → middleware.RequirePerm(key)      key not held → 403 (IsSystem bypasses)
  → d.Validate (spec request check) → handler → service: scope check (S05) → 404 when out of scope
```

The per-route chain is built in each `apps/api/internal/modules/<module>/routes.go`. Copy the
`route` helper of `apps/api/internal/modules/rbac/routes.go`.

**S01 exception:** a self-service route under `apps/api/internal/modules/me/` touches only the
token's own account rows and has no `RequirePerm`. The rule lives in
`../backend-dev-flow/references/rules/security.md` → S01; its tests in
`../backend-dev-flow/references/rules/testing.md` → T02. HRIS has no global lookup route.

## Add a permission (checklist A)

1. Add the key to `packages/contract/permissions.yaml`: `key`, `group`, Indonesian `description`,
   `level`, and `depends_on`. Do not edit a generated file.
2. Key format: flat, colon-namespaced, lowercase (`user:read`, `system:division:manage`).
   No wildcards, no hierarchy.
3. Run `bun run --cwd packages/contract generate`. It writes `packages/contract/src/permissions.gen.ts`
   and `apps/api/internal/platform/rbac/permissions_gen.go`. The Go constant is the key in
   PascalCase (`rbac.UserRead`).
4. Run `bun run --cwd packages/contract gate`. The drift check and the catalog tests must pass.
5. System positions bypass every check, so they need no change. Give a non-system role the key
   through the RBAC screens (`PUT /api/app/rbac/roles/{id}/permissions`) or the seed
   (`bun run --cwd apps/api seed:rbac`).
6. Lock the key in the module docs (`docs/modules/<module>/api.md`) before the BE and FE tracks start.
7. **Cross-track item, owned by the `fe` track.** The key must match a scope in `SCOPE_DEFINITIONS` of
   `apps/web/src/features/rbac/permission/permission-scopes.ts`. Otherwise it falls into the `unknown` scope.
   The test `apps/web/src/test/rbac/permission-scopes.test.ts` fails then. The contract track never
   writes `apps/web`. Put this item in the plan as an `fe` task that depends on the contract commit.

## Gate an endpoint (checklist B)

- [ ] The route chain holds `d.Guard.Authenticate`, `d.Guard.RequireActive`, then
      `middleware.RequirePerm(rbac.<Key>)`, then the optional body limit, then `d.Validate`.
      Read, list, detail, and export → read key. Create → create or write key. Update → update or
      write key. Delete → delete key. A sensitive action → its own key.
- [ ] Every sub-route is gated too. No route relies on another route (BSEC001).
- [ ] The service receives the actor from `auth.UserFrom(ctx)`, never from the body (S10).
- [ ] Data with an owner: the service checks scope and returns 404 when out of scope.
- [ ] A response field that only some readers may see is stripped in the handler with `rbac.HasPerm(user, key)`.
- [ ] `middleware.RequireAnyPerm(keys...)` only when several roles legitimately read the same data. Write the reason.
- [ ] A non-system actor who sets a role or keys passes the S2-F2 subset rule (below).
- [ ] The frontend gates the page, the actions, and the sidebar entry with the same key (`frontend-auth`).
- [ ] To list the routes or callers a guard must cover, read every write route and caller. Never use a verb grep (L181).
- [ ] Run the session-end cleanup on every path that rejects a session: timer, token expiry, and a failed guard (L184).

## The S2-F2 subset rule

A non-system actor manages an account only when the actor holds every key of that account. A
non-system actor assigns a role only when the actor holds every key of the role. Both checks call
`rbac.MissingPermissions(held, required)` (`apps/api/internal/platform/rbac/assign.go`) with
the actor's keys read from the database in the transaction, never from token claims. Examples:
`apps/api/internal/modules/rbac/service_account.go`, `apps/api/internal/modules/user/service.go`.

## Auth tests (checklist C)

Tokens come from `auth.Tokens.EncryptAccess(...)` with a live refresh family. Copy the `token`
helper of `apps/api/internal/modules/rbac/helpers_test.go`. An arbitrary `Sub` fails `Authenticate` with 401.

- [ ] No token → 401.
- [ ] Token **without** the key and `IsSystem: false` → 403. A system token bypasses `RequirePerm`, so it never proves a 403.
- [ ] Token with exactly the needed key (`IsSystem: false`) → success. Use the system token only for setup.
- [ ] A read-only token on a write route → 403.
- [ ] Scope: another user's resource → 404; a blocked self-action → 403.
- [ ] A sensitive action (role change, approval) has its own key, not a generic write (S14).
- [ ] A new check that reads the actor from the database: seed the actor rows first (L051).

## Common mistakes

| Mistake | Result | Fix |
|---|---|---|
| Route without `RequirePerm` | Any active user can call it; `check:security` fails (BSEC001) | `RequirePerm` in the chain; a 403 test per endpoint, except a route under `me/` |
| Read key on a write route | Read-only users can write | Map action → key (checklist B) |
| 403 test token with `IsSystem: true` | The test gets 200, or passes for the wrong reason | 403 tokens are always `IsSystem: false` |
| Scope check returns 403 | Confirms that the id exists | Return 404 |
| Key typed as a raw string | A typo gives 403 for real users | Use the generated `rbac.<Key>` constant |
| Actor taken from the request body | A user acts as someone else | `auth.UserFrom(ctx)` |
| Permission checked only in the BFF or the browser | The API is open to any caller with a token | The Go `RequirePerm` is the boundary |
| Backend gated, no frontend layer | Read-only users see pages and buttons that always 403 | `frontend-auth` checklist |
| A role save drops the keys of a scope that a mode hides | The keys are lost when the mode flips back | The server keeps that scope's stored keys under the role lock (L357) |
