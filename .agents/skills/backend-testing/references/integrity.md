# Integrity Tests — Races, Idempotency, N+1, Scope, Abuse Cases, Workers

T01–T06 prove that one request does the right thing. These tests prove that the wrong request,
the repeated request, and the parallel request cannot cheat (T07–T11). Write them at the service
level against the real test database; add a route-level twin when the middleware matters.

The examples use the target leave domain (`LeaveRequest`, `LeaveBalance`,
`backend-dev-flow` → `references/rules/data.md`). They are patterns, not existing code.

## Service level and route level

| Test | Service level | Route level |
|---|---|---|
| Race (T07) | Goroutines or a held-lock race on the service function | Two parallel requests when the race spans middleware |
| Idempotency (T08) | Same key twice, other payload, parallel | 200 on replay versus 201 on first, one activity-log row |
| Scope (T10 → S05) | Another actor → not-found error | Another user's token → 404 |
| Abuse cases (T11) | The refusal and the unchanged state | The status and code |

## Race — Pattern A: parallel calls (T07)

```go
func TestParallelLeaveGrantsDoNotLoseAnUpdate(t *testing.T) {
	e := newEnv(t)
	seedBalance(t, e, 10)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, reason := range []string{"A", "B"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := e.svc.Adjust(ctx, adjustInput(5, reason, uuid.NewString()), actor); err != nil {
				t.Error(err) // t.Fatal is not allowed in a goroutine
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := balanceOf(t, e, employeeID, year); got != 20 {
		t.Fatalf("balance = %d, want 20", got)
	}
}
```

For "exactly one wins" cases, collect each result and assert both sides:

```go
results := make(chan error, 10)
// start 10 goroutines that each call Cancel and send the error to results
var ok, conflict int
for err := range results {
	var app *httpx.AppError
	switch {
	case err == nil: ok++
	case errors.As(err, &app) && app.Status == http.StatusConflict: conflict++
	default: t.Fatalf("unexpected error: %v", err)
	}
}
if ok != 1 || conflict != 9 { t.Fatalf("ok=%d conflict=%d", ok, conflict) }
```

- N ≥ 10 for balance and money paths. The test pool has 8 connections (`dbtest.Run`). A function that
  holds one connection and waits for a second can deadlock the test at high N: fix the function.
- Assert the database: final balance, row counts, change rows.
- Run the package with `-race` (`bun run --cwd apps/api test` does).

## Race — Pattern B: deterministic held-lock race (T07)

Parallel calls can finish in order by luck. Hold the lock in a test transaction, start the request,
check that it still waits, then release. Prove the test by removing the guard once: it must fail (L036, L009).
HRIS examples: `holdLock`, `holdTx`, `sendAsync`, and `wantPending` in `apps/api/internal/modules/rbac/helpers_test.go`, used by
`apps/api/internal/modules/rbac/lockwait_test.go`.

```go
func TestApprovalWaitsOnTheBalanceRowLock(t *testing.T) {
	e := newEnv(t)
	release := e.holdTx(func(exec func(string, ...any)) {
		exec(`SELECT id FROM leave_balances WHERE id = $1 FOR UPDATE`, balanceID)
	})
	pending := e.sendAsync("POST", approvePath, token, body)
	wantPending(t, pending) // the request must still wait after a short pause
	release()
	rec := <-pending
	// assert exactly the allowed outcome and the final state
}
```

Observe lock owners through `pg_locks`; scope assertions to the blocked session and the current database (L153, L524).
Typical cases: last leave day, cancel or approve twice, two documents that get the same
number, a role change and a posting, a role assignment and a permission grant.

## Idempotency (T08)

```go
func TestIdenticalRetryReplaysTheFirstResult(t *testing.T) {
	e := newEnv(t)
	first, _ := e.svc.Adjust(ctx, payload(key), actor)
	second, _ := e.svc.Adjust(ctx, payload(key), actor)

	if first.Replayed || !second.Replayed { t.Fatal("want first not replayed, second replayed") }
	if got := balanceOf(t, e, employeeID, year); got != 5 { t.Fatalf("balance = %d", got) }
}

func TestSameKeyWithAnotherPayloadIs409(t *testing.T) {
	e := newEnv(t)
	_, _ = e.svc.Adjust(ctx, payload(key), actor)
	_, err := e.svc.Adjust(ctx, payloadDays(key, 6), actor)
	wantAppError(t, err, http.StatusConflict, "IDEMPOTENCY_CONFLICT")
	// the balance stays 5
}
```

Also test: concurrent identical requests post once (Pattern A, assert one non-replayed result), and a key is scoped per actor
(another actor with the same key is not a replay). Count every side effect: the document, balances, attachments,
change rows. At the route level, the replay returns 200 (not 201) and writes no second activity-log row.

## Statement count (T09) — gap

HRIS has no statement-count helper. Until a helper exists:
- review every list and detail function for a query in a loop (D09);
- run `EXPLAIN ANALYZE` on new queries (`backend-database` → `references/performance.md`);
- write "T09 helper missing" in the plan's gaps when a list or detail function changes.
Building the helper (for example a `pgx` tracer used only by tests) is its own task; ask the user first.

## Scope (T10 → S05)

HRIS has no tenant (S09). Test the owner and self rules instead:

```go
func TestAnotherUserCannotReadAnImportPreview(t *testing.T) {
	id := previewAs(t, "owner@test.local")
	_, err := e.svc.GetPreview(ctx, id, "intruder@test.local")
	wantAppError(t, err, http.StatusNotFound, "")
}
```

Also: a self-service route ignores a foreign id; an actor cannot suspend or delete their own
account (403); a non-system actor cannot assign a role with keys they do not hold (403, S2-F2:
`apps/api/internal/modules/rbac/account_test.go`).

## Abuse cases (T11)

One test per row of `docs/modules/<module>/README.md` → Abuse cases. The test name says the abuse
and the refusal. Assert that the state did not change, not only the error.

### Client-computed field is ignored (S10)

```go
func TestCreateIgnoresAClientStatus(t *testing.T) {
	rec := e.do("POST", "/api/app/leave/requests", token, map[string]any{"employee": slug, "status": "APPROVED"})
	wantStatus(t, rec, http.StatusCreated)
	if got := str(data(t, rec), "status"); got != "DRAFT" { t.Fatalf("status = %q", got) }
}
```

### Zero or negative amount (S12)

```go
for _, days := range []int{0, -5} {
	wantStatus(t, e.do("POST", url, token, body(days)), http.StatusUnprocessableEntity)
}
// the balance stays the same
```

### Use above the balance (S12)

```go
_, err := e.svc.Request(ctx, input(balance+1), actor)
wantAppError(t, err, http.StatusConflict, "LEAVE_BALANCE_INSUFFICIENT")
// the balance stays the same
```

### Posted record cannot change (S13)

No route updates or deletes a posted document (review the route file). The only path is a
reversal: cancel once → success; cancel again → 409 `LEAVE_REQUEST_CANCELLED`; the balance
returns to its earlier value exactly once.

### Self-decision (S14)

```go
_, err := e.svc.Approve(ctx, requestSlug, body, requesterActor)
wantAppError(t, err, http.StatusForbidden, "")
```

### CSV formula (S18)

```go
func TestReportCSVPrefixesFormulaCells(t *testing.T) {
	createEmployee(t, e, `=HYPERLINK("http://evil","x")`)
	csv := reportCSV(t, e, "ALL")
	if !strings.Contains(csv, "'=HYPERLINK") { t.Fatal("formula cell not escaped") }
}
```

## Jobs

- Call the worker `Work` function with a fake job: `&river.Job[Args]{JobRow: &rivertype.JobRow{ID: 1}, Args: args}`.
- Assert the database result, the output, and that a second run with the same input gives the same rows (J03).
- An invalid payload returns `river.JobCancel` before any write (J06).
- Reference: `apps/api/internal/modules/activitylog/jobs_test.go`.

## Error mapping without HTTP

A pure mapping (SQLSTATE → `AppError`) gets a unit test with a constructed error:

```go
err := &pgconn.PgError{Code: "23505", ConstraintName: "employees_email_key"}
if pgCode(err) != pgUniqueViolation { t.Fatal("not mapped") }
```
