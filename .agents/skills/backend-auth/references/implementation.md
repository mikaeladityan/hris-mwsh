# Auth Implementation — Tokens, Middleware, Actor

```
apps/api/internal/
├─ platform/auth/tokens.go          # Tokens: EncryptAccess, DecryptAccess, EncryptRefresh, DecryptRefresh, NewJTI, NewFamilyID
├─ platform/auth/password.go        # HashPassword, VerifyPassword (argon2id PHC string)
├─ platform/auth/passwordrules.go   # PasswordRuleViolations
├─ platform/auth/user.go            # auth.User, WithUser, UserFrom, WithAccount, AccountFrom
├─ platform/rbac/                   # permissions_gen.go (generated keys), HasPerm, HasAnyPerm, assign.go, actas.go
├─ platform/httpx/middleware/guard.go   # Guard: Authenticate, RequireActive, RequireActAsCapability
├─ platform/httpx/middleware/perm.go    # RequirePerm, RequireAnyPerm, RequireSystem, ForbidActAs
├─ platform/httpx/middleware/bff.go     # BFFCredential, ClientIP
└─ modules/auth/                    # login, refresh, logout, me
```

## Tokens — `apps/api/internal/platform/auth/tokens.go`

PASETO **v3.local** (symmetric, encrypted) through `aidanwoods.dev/go-paseto`. The key is
`PASETO_LOCAL_KEY`: 32 bytes as 64 hex characters. `NewTokens` refuses another format.

- `AccessClaims` hold `Sub`, `Role`, `Perms`, `IsSystem`, `Email`, `Fid` (refresh family), `IssuedAt`, and
  `Act` (the real actor of an act-as token).
- `RefreshClaims` hold `Sub`, `JTI`, and `FID`.
- `EncryptAccess(claims, IssueOptions)` sets `exp` from the access TTL. `IssueOptions` may set
  `IssuedAt` or `ExpiresAt`.
- `DecryptAccess(raw)` fails for a bad, foreign, or expired token, and for a refresh token.
- Login reads the role of the account and puts `Perms` and `IsSystem` in the access token.
  Permissions change only at the next refresh or login.
- Refresh tokens rotate: each refresh issues a new `JTI` in the same family. A reused `JTI` revokes the family.
- Login verifies the password against `dummyPasswordHash` when the email is unknown. Every failure
  returns the same message (S15). Code: `apps/api/internal/modules/auth/service.go`.
- Passwords are argon2id PHC strings (`apps/api/internal/platform/auth/password.go`).
- The BFF holds both tokens in the Redis session; the browser holds neither (ADR 0033).
  `POST /api/auth/refresh` and `/logout` receive the refresh token from the BFF.

## `Guard.Authenticate` — `apps/api/internal/platform/httpx/middleware/guard.go`

1. Read `Authorization: Bearer <token>`. A missing or empty token answers 401.
2. `DecryptAccess` the token. A failure answers 401 `Invalid or expired access token`.
3. One query (`ReadAuthState`) asks Postgres whether the token may pass: the account exists, is not
   revoked (`sessions_revoked_at`), and the refresh family is live (ADR 0010). Postgres is the only
   authority; a Redis failure neither ends nor keeps a token.
4. An act-as token resolves the target from the database and the Redis session; every failure
   answers 401 `ACT_AS_ENDED` (ADR 0007).
5. Put `auth.User` in the context with `auth.WithUser`.

`Authenticate` and `RequireActive` run on every protected route, through the route chain of the module.

## `Guard.RequireActive`

A missing account answers 401. A status other than `ACTIVE` answers 403 `Account is not active`.
A suspended user loses access at once, even with a valid token.

## `RequirePerm`, `RequireAnyPerm`, `RequireSystem`, `ForbidActAs` — `perm.go`

```go
mux.Handle("GET "+basePath+"/roles", httpx.Chain(httpx.Handler(h.listRoles),
    d.Guard.Authenticate, d.Guard.RequireActive,
    middleware.RequirePerm(rbac.SystemRoleManage), d.Validate))
```

- `rbac.HasPerm(user, key)` is true when `user.IsSystem` or `user.Perms` holds the key.
- `RequireAnyPerm(keys...)` passes on any one key, or on `IsSystem`.
- `RequireSystem` allows only system accounts.
- `ForbidActAs` answers 403 `ACT_AS_BLOCKED` during an act-as session. Put it after `RequirePerm`.
- `Guard.RequireActAsCapability` guards `me/act-as`: the caller holds a grant with a Division, or a system Position.

## The actor in a handler

```go
user, _ := auth.UserFrom(r.Context())
res, err := h.svc.Create(r.Context(), user, body)
```

- Never trust an actor id or email from the body or the path (S10).
- During act-as, `user` is the target and `user.Act` names the real actor. The activity log
  records the real actor (`apps/api/internal/platform/activity/`).
- A decision that must see the current access (role assignment, permission grants) re-reads the
  actor from the database inside the transaction. Example: `readActorAccess` in
  `apps/api/internal/modules/rbac/service_account.go`.

## Field gating

No HRIS handler gates a field yet. Pattern for a future module (not existing code):

```go
canSeeSalary := rbac.HasPerm(user, rbac.<SalaryReadKey>)
if !canSeeSalary { item.Salary = nil }
```

## BFF credential

The global chain starts with `middleware.BFFCredential(cfg.BFFSecret)`. It refuses a call without the
shared secret before any other work (BR3). `middleware.ClientIP()` then reads the client IP header (BR7).
Only `GET /health` stands outside the credential.

## Rate limits (S15)

Rules and limiter list: `../../backend-dev-flow/references/rules/security.md` → S15. The limiter is
`middleware.RateLimit` (`apps/api/internal/platform/httpx/middleware/limits.go`), backed by Redis.
