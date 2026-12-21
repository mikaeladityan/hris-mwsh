# Cross-Module Work — Shared Primitives, Shared Transactions, Side Effects

Rules: A02 (no module imports another module, `arch:module-never-imports-module`), A03 (acyclic),
A08 (`platform` imports no module), D03 (transactions).

## The boundary

A module is a folder under `apps/api/internal/modules/` (`auth`, `me`, `rbac`, `user`, `master`, `activitylog`).
No module imports another module. No pair is allowed: the old lane E (declared edges, ADR 0030) does not exist in Go.
Shared code moves to `apps/api/internal/platform/<pkg>` (lane L only).

| Need | Mechanism |
|---|---|
| Two modules apply the same domain primitive (RBAC assignment checks, act-as session) | A function in `apps/api/internal/platform/<pkg>` that takes plain values or a `store.DBTX` (`rbac.MissingPermissions`, `rbac.IsProtectedRole`, `rbac.ReadActAsActor`) |
| Two modules run the same SQL statement | The shared query goes in `apps/api/internal/platform/db/queries.sql` (the platform store), or each module keeps its own copy in its own `queries.sql`. The `LockAccountSessions` and `StampAccountRevocation` queries exist once per module store; the lock key constants must stay equal |
| A module reads another module's rows for its own decision | A read-only query in its own `queries.sql`, with a comment that names the owner. Prefer a `platform` reader when a second module needs the same read |
| Wire types used by both modules | The generated types of `apps/api/internal/contract` |
| A reaction that must not fail the original request | A River job (`backend-jobs`, J02) |

A `store` package belongs to one module. Never import `modules/<other>/store`.

## Sharing a transaction

The shared primitive takes the caller's transaction. The caller owns the transaction, the business
document, and the activity log.

```go
// apps/api/internal/platform/<pkg>: takes plain values and the caller's DBTX
func AssertRoleAssignable(ctx context.Context, q *store.Queries, actor Actor, roleID string) error

// a module service
err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
    q := store.New(tx)
    if err := q.LockAccountSessions(ctx, accountID); err != nil { return err }
    // … the change, then StampAccountRevocation in the same transaction
    return nil
})
```

A service function that other code in the same module may call inside a transaction takes `db store.DBTX` (or a `*store.Queries`) as a parameter.

## Lock order across modules

When two modules lock the same rows, they must take the locks in one documented order, or they deadlock.
The order lives next to the lock constants:
- the account session lock first (`accountSessionLockNamespace`, key 7302001 + hash of the account id), before the RBAC locks and before any row write;
- RBAC: `lockDivisionTree` → `lockPositionOrder` → `lockRbacGrant` (`apps/api/internal/modules/rbac/helpers.go`).

A new lock joins the documented order; write it in the comment block.

## Side effects

| Need | Mechanism |
|---|---|
| May be lost and has a recovery | A best-effort `client.Insert` after the commit; the call logs its own error |
| Must happen (import, payroll run, cleanup) | A River job with `UniqueOpts`; a status endpoint for the user |
| Must happen and must stay consistent with a DB change | `client.InsertTx` in the same transaction (J02) |

Never call another module only to trigger its side effect. That reverses the dependency.
