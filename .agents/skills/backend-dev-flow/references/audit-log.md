# Audit — Activity Log and Domain History

Rule S02: every mutating handler writes the activity log after the service succeeds. Rule S17:
durable history of documents lives in domain tables written in the same transaction. HRIS has
two audit levels; use the one the change needs, often both.

| Level | Table | Written by | Lifetime | Use for |
|---|---|---|---|---|
| Activity log | `logging_activities` (`email`, `activity`, `description` ≤ 255, `created_at`) | Handler: `activity.Writer.Log` after the service call | Operational: the cleanup River jobs prune it (a daily retention run and a manual clean) | "Who did what" for every POST/PUT/PATCH/DELETE |
| Domain history | A `<document>_changes` table, reversal and correction rows (none in HRIS yet; a target example is `leave_request_changes`) | Service, inside the `db.InTx` of the change | Permanent; no update or delete path | Before/after of documents, approvals, reversals, sensitive actions (S13, S14) |

## Activity log — `apps/api/internal/platform/activity/activity.go`

```go
// activity values: Create, Update, Delete, Clean, Login, Logout
w := activity.New(pool, logger)                                   // a Writer on a pool or a transaction
w.Log(ctx, activity.Create, "Division: Finance [fin]")            // fail-safe; identity from the request context
w.LogTx(ctx, tx, activity.Update, "…")                            // inside the caller's transaction
w.LogFor(ctx, email, activity.Login, "…")                         // an explicit actor (auth, workers)
w.LogAs(ctx, actorEmail, actAsTarget, activity.Clean, "…")        // an act-as or system actor
```

- `Log` reads the actor from the request context (`auth.UserFrom`). It catches and logs a write error, so an audit failure never fails a request that already committed.
- `LogTx` and `LogAsTx` write inside the caller's transaction. Use them when the audit row must commit or roll back with the change. A failure then fails the change.
- In an act-as session (ADR 0007) the entry names the real actor, and the description starts with `[act-as <target email>] `.
- A description over 255 characters is cut to 252 characters and `...`.
- Workers and auth handlers without a user context use `LogFor` or `LogAs` (the `activitylog` cleanup worker uses `LogAs` with `system@system.local` for the retention run).

### Use in a handler

Pattern with the target module `employee` (real HRIS use: `apps/api/internal/modules/rbac/handler_division.go`):

```go
func (h *handler) create(w http.ResponseWriter, r *http.Request) error {
    body, err := decodeBody[contract.RequestEmployee](r)
    if err != nil { return err }
    data, err := h.svc.create(r.Context(), body)
    if err != nil { return err }
    h.activity.Log(r.Context(), activity.Create, fmt.Sprintf("Employee: %s [%s]", data.Name, data.Code))   // after success, before the response
    httpx.WriteSuccess(w, http.StatusCreated, data)
    return nil
}
```

Description conventions: `<Entity>: <name> [<code>]` for create and update, `Soft deleted <entity> <slug>`,
`Restored <entity> <slug>`, `Cleaned <n> trashed <entities>`, `Report <entity>: csv, scope=<scope>, columns=<n>`.
Descriptions in existing modules may be Indonesian. Never put a secret or a full payload in a description (S03).

### No machine check

The old R002 check is retired. No tool finds a mutating handler without a log call. The guard is
the route test of T02: each mutation test asserts one `logging_activities` row with the expected `activity`.
Known exemptions: the refresh handler (token rotation), an enqueue-only handler (the worker logs), and a preview that writes only a cache.
Write the reason in a comment at the handler.

## Domain history — in the service transaction

Pattern with the target `LeaveRequest` (not existing code):

```go
err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
    q := store.New(tx)
    n, err := q.ApproveLeaveRequest(ctx, store.ApproveLeaveRequestParams{ID: id, ExpectedVersion: v})
    if err != nil { return err }
    if n != 1 { return errStaleVersion() }
    return q.InsertLeaveRequestChange(ctx, store.InsertLeaveRequestChangeParams{
        LeaveRequestID: id, Type: "APPROVED", Before: before, After: after, CreatedBy: actorEmail,
    })
})
```

- The change table has a `type` enum, `reason`, `before` and `after` (`jsonb`), `created_by`, `created_at`, and a foreign key to its document with `ON DELETE RESTRICT`.
- Redact `before`/`after`: no passwords, tokens, or file contents.
- A new document type with approvals, reversals, or corrections gets its own change table in the migration that creates the document. Write it in the module's `data.md`.

## Tests

- Route test: a mutating endpoint writes one `logging_activities` row with the expected `activity` (query by the email of the test token and `created_at` after the call).
- Service test: a document action writes one change row with the expected `type`, `before`, `after`, and `reason`.
- A failed action (409, 400) writes no change row.
