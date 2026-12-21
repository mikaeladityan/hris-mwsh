# Example — Domain Action with a State Transition

`POST /api/app/leave/requests/{slug}/cancel` cancels an approved leave request and returns its days to the
balance. It shows every integrity rule a document action needs: replay first (S11), a row lock
(D14), a version and status check (D12), a cancellation row instead of an edit (S13), an atomic
balance change (D08), and an activity log only for the first success (S02).
This is a pattern for the target leave domain (`docs/product-context.md`), not existing code.
HRIS code with the same parts: the RBAC services take row and advisory locks
(`apps/api/internal/modules/rbac/service_account.go`, `apps/api/internal/modules/rbac/helpers.go`).
HRIS has no Go idempotency helper yet; the first S11 endpoint adds one to `apps/api/internal/platform/`.
The names `result`, `resultOf`, `viewOf`, `findReplay`, `hashRequest`, and `errStaleVersion` below are part of the
pattern: `result` holds `Request` (the response body) and `Replayed`.

## Contract (spec)

The request schema `RequestLeaveRequestCancel` in `packages/contract/openapi/components/<module>.yaml` holds
`expected_version` (required), `idempotency_key` (UUID, required), and `reason`. It needs its own schema because
the lock field is required, which the create schema does not need (H01).

Errors: 404 `LEAVE_REQUEST_NOT_FOUND`, 400 `LEAVE_REQUEST_STATE_INVALID` (only an approved request
can be cancelled), 409 `STALE_VERSION`, 409 `LEAVE_REQUEST_CANCELLED`, 409 `IDEMPOTENCY_CONFLICT`.

## Queries

```sql
-- name: LockLeaveRequestBySlug :one
SELECT id, status, version, balance_id, days FROM leave_requests WHERE slug = @slug FOR UPDATE;

-- name: FindCancelReplay :one
SELECT * FROM leave_request_changes WHERE scope = @scope AND idempotency_key = @key;

-- name: InsertCancellation :one
INSERT INTO leave_request_changes (id, leave_request_id, kind, scope, idempotency_key, request_hash, reason, created_by)
VALUES (@id, @leave_request_id, 'CANCELLED', @scope, @key, @request_hash, @reason, @created_by)
RETURNING *;

-- name: CreditLeaveBalance :execrows
UPDATE leave_balances SET days = days + @days WHERE id = @id;

-- name: CancelLeaveRequestIfVersion :execrows
UPDATE leave_requests SET status = 'CANCELLED', version = version + 1, updated_at = now() AT TIME ZONE 'UTC'
WHERE id = @id AND version = @expected_version;
```

A unique index on `(scope, idempotency_key)` in the change table makes a parallel identical request fail with `23505` (D13).

## Service

```go
// Cancel cancels an approved leave request once. It replays an identical retry.
func (s *Service) Cancel(ctx context.Context, slug string, in cancelInput, actor actorRef) (result, error) {
	scope := "cancel:" + actor.ID                                  // key scoped per actor
	hash := hashRequest(slug, in.ExpectedVersion, strings.TrimSpace(in.Reason))
	q := store.New(s.pool)

	// Replay first: a retry after the version changed still returns the first cancellation.
	if replay, err := findReplay(ctx, q, scope, in.IdempotencyKey, hash); err != nil || replay != nil {
		return resultOf(replay, true), err
	}

	var out result
	err := s.inTx(ctx, func(q *store.Queries) error {
		// Request row lock first, then the balance row (lock order, D14).
		locked, err := q.LockLeaveRequestBySlug(ctx, slug)
		if isNoRows(err) {
			return errRequestNotFound()
		}
		if err != nil {
			return err
		}
		// A concurrent identical cancel committed while this one waited.
		if replay, err := findReplay(ctx, q, scope, in.IdempotencyKey, hash); err != nil || replay != nil {
			out = resultOf(replay, true)
			return err
		}
		if locked.Version != in.ExpectedVersion {
			return errStaleVersion()
		}
		if locked.Status == "CANCELLED" {
			return httpx.Conflict("Pengajuan cuti sudah dibatalkan", "LEAVE_REQUEST_CANCELLED", nil)
		}
		if locked.Status != "APPROVED" {
			return httpx.BadRequest("Hanya cuti yang disetujui dapat dibatalkan", "LEAVE_REQUEST_STATE_INVALID")
		}
		// S13: a new cancellation row; the original changes only its status and version.
		if _, err := q.InsertCancellation(ctx, cancellationParams(locked, scope, in, hash, actor)); err != nil {
			return err
		}
		// D08: one guarded atomic update returns the days.
		if _, err := q.CreditLeaveBalance(ctx, store.CreditLeaveBalanceParams{ID: locked.BalanceID, Days: locked.Days}); err != nil {
			return err
		}
		n, err := q.CancelLeaveRequestIfVersion(ctx, store.CancelLeaveRequestIfVersionParams{ID: locked.ID, ExpectedVersion: in.ExpectedVersion})
		if err != nil {
			return err
		}
		if n != 1 {
			return errStaleVersion()
		}
		out = result{Request: viewOf(locked)}
		return nil
	})
	// A parallel identical request won the unique (scope, key): return its result.
	if pgCode(err) == pgUniqueViolation {
		return s.resolveConcurrent(ctx, scope, in.IdempotencyKey, hash)
	}
	return out, err
}
```

## Handler

```go
func (h *handler) cancel(w http.ResponseWriter, r *http.Request) error {
	user, _ := auth.UserFrom(r.Context())
	body, err := decodeBody[contract.RequestLeaveRequestCancel](r)
	if err != nil {
		return err
	}
	res, err := h.svc.Cancel(r.Context(), r.PathValue("slug"), toCancelInput(body), actorOf(user))
	if err != nil {
		return err
	}
	if res.Replayed { // no second activity log
		httpx.WriteSuccess(w, http.StatusOK, res.Request)
		return nil
	}
	h.svc.activity.Log(r.Context(), activity.Update, "Pembatalan cuti "+res.Request.Slug+": "+body.Reason)
	httpx.WriteSuccess(w, http.StatusCreated, res.Request)
	return nil
}
```

## Route

```go
route("POST "+basePath+"/requests/{slug}/cancel", h.cancel, middleware.RequirePerm(rbac.LeaveCancel)) // dedicated key (S14)
```

## Tests

- Success: one cancellation row, the original `CANCELLED` with `version + 1`, the balance back.
- Replay with the same key and body → 200, `Replayed`, no new rows (T08).
- Same key, other reason → 409 `IDEMPOTENCY_CONFLICT`.
- Stale `expected_version` → 409 `STALE_VERSION`; a second cancel with a new key → 409 `LEAVE_REQUEST_CANCELLED`.
- Parallel cancels with different keys → one success (T07, held-lock race: `holdLock` in `apps/api/internal/modules/rbac/helpers_test.go`).
- 401 without a token, 403 with `leave:read` only (T02).

A simpler state change without a balance or idempotency (soft delete, status toggle) only needs the
conditional update with a row-count check (D12) — `../backend-module/templates/04-service.md`.
