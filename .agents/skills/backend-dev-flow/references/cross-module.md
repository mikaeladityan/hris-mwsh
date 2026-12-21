# Cross-Feature Work — Shared Primitives, Shared Transactions, Side Effects

Rules: A02 (no cross-feature import outside the ADR 0030 allow list, arch S1), A03 (acyclic),
A08 (lib imports no module), D03 (transactions).

## The boundary

A top-level feature is the first folder under `src/modules/application/` (`rbac`, `user`, `me`,
`activity-log`, …). A service does not import a file of another top-level feature,
unless the pair is a declared provider edge (lane E) in `s1-allowed-edges.ts` (ADR 0030).
Sub-features inside one top-level feature may import each other.

Lane L: shared domain code lifts to `src/lib/<topic>` or `src/queues/<topic>.queue.ts`.
Lane E: the code stays with its owner and the importer has an allow-list entry with a reason and
a doc link. HRIS has no lane E edge today. A new edge needs a new entry and a recorded decision.

| Need | Mechanism |
|---|---|
| Two features apply the same domain primitive (RBAC locks, role assignment, session revocation), and its imports belong to one feature (lane L) | A function in `src/lib/` (or `src/queues/` for a queue helper) that takes plain values and a `Prisma.TransactionClient` (`takeLock`, `assertRoleAssignable`, `lockAccountSessions`) |
| A feature needs a large domain helper of another feature, and a lift would drag its closure into `lib` (lane E) | An import through a declared edge in `s1-allowed-edges.ts`; the code stays with its owner |
| Two sub-features of one feature share helpers | A `<topic>.shared.ts`, `<topic>.utils.ts`, or `<topic>.service.ts` at the feature root (`rbac/rbac.shared.ts`); a new `internal/` folder is a design change (A01) |
| A feature reads another feature's rows for its own decision | Prisma in its own service, read-only, with a comment that names the owner; prefer a `src/lib/` reader when a second feature needs the same read |
| Wire types used by both features | `@hris/shared` schemas and enums |
| A reaction that must not fail the original request | A BullMQ job enqueued after the commit (`backend-jobs`, J02) |

## Sharing a transaction

The shared primitive takes the caller's transaction client. The caller owns the transaction,
the business document, and the audit.

```ts
// src/lib/account-session-lock.ts
export async function lockAccountSessions(tx: Prisma.TransactionClient, accountId: string): Promise<void> { /* advisory lock per account */ }
```

```ts
// a feature service (user, rbac/account, me, auth all call it)
await prisma.$transaction(async (tx) => {
    await lockAccountSessions(tx, record.account_id);
    // ... the change, then stampAccountRevocation(tx, ...) in the same transaction
});
```

A service function that other code in the same feature may call inside a transaction takes
`db: Prisma.TransactionClient = prisma` as its last parameter.

## Lock order across features

When two features lock the same rows, they must take the locks in one documented order, or they
deadlock. The order lives next to the primitive:
- account sessions: `lockAccountSessions` first, before `RBAC_GRANT` and before any row write
  (`src/lib/account-session-lock.ts`);
- RBAC: `DIVISION_TREE` → `POSITION_ORDER` → `RBAC_GRANT` advisory locks (`src/lib/rbac/locks.ts`).
A new lock joins the documented order; write it in the comment block.

## Side effects

| Need | Mechanism |
|---|---|
| May be lost and has a recovery (sheet mirror) | `void enqueue<X>SheetSync(...)` after the write; the enqueue catches and logs |
| Must happen (import, payroll run, cleanup) | A BullMQ job with a deterministic `jobId`; status endpoint for the user |
| Must happen and must stay consistent with a DB change | Open decision: HRIS has no outbox (J02) |

Never call another feature only to trigger its side effect. That reverses the dependency.
