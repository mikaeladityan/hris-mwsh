package settings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// requestLockNamespace is the first key of the idempotency lock (D14). Rbac holds 7_301_001 to
// 7_301_003 and 7_302_001; this one is the next free namespace.
const requestLockNamespace int32 = 7_303_001

// Result types that `settings_requests` stores.
const (
	resultCompany       = "company"
	resultLocation      = "location"
	resultReferenceItem = "reference_item"
	resultVersion       = "version"
	resultChange        = "change"
)

// request is one write that carries an `idempotency_key` (S11, AB7). The key is lower case in the
// lock, the lookup, the stored row, and the hash (L469). The hash covers the operation and the
// request fields without the key, so the same key on another operation or body is a reuse.
type request struct {
	accountID string
	key       string
	hash      []byte
}

// newRequest builds the request identity. operation names the route and its path values, such as
// "reference_item.create:employee_type"; payload is a struct or map of the body without the key.
func newRequest(accountID, key, operation string, payload any) (request, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return request{}, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(append([]byte(operation+"\x00"), raw...))
	return request{accountID: accountID, key: strings.ToLower(key), hash: sum[:]}, nil
}

// replayed is the stored result of an earlier run of the request.
type replayed struct {
	resultType string
	resultID   string
}

// begin takes the request lock, then reads the stored request. It is the first statement of the
// transaction that holds the effect, so two parallel requests with one key run one after the other:
// the second one finds the row of the first and replays it. It returns nil when the key is new, and
// 409 IDEMPOTENCY_KEY_REUSED when the key was used with another operation or body.
//
// Lock order (D14): the account row of the actor first, then the request lock, then the request row.
// The company access route of rbac locks the same account row for update before its own insert into
// `settings_requests`. A request row inserted before the account lock would close a wait cycle with it
// (SQLSTATE 40P01).
func (r request) begin(ctx context.Context, q *store.Queries) (*replayed, error) {
	if err := q.LockRequestAccount(ctx, r.accountID); err != nil {
		return nil, fmt.Errorf("lock request account: %w", err)
	}
	if err := q.TakeRequestLock(ctx, store.TakeRequestLockParams{
		Namespace: requestLockNamespace, RequestKey: r.accountID + ":" + r.key,
	}); err != nil {
		return nil, fmt.Errorf("take request lock: %w", err)
	}
	return r.peek(ctx, q)
}

// peek reads the stored request without a lock. A write whose guards depend on the clock or on later
// state calls it before those guards, so a replay returns the first result even when a guard would
// now refuse the request (L232). The same lookup runs again under the lock in begin.
func (r request) peek(ctx context.Context, q *store.Queries) (*replayed, error) {
	row, err := q.GetSettingsRequest(ctx, store.GetSettingsRequestParams{AccountID: r.accountID, IdempotencyKey: r.key})
	if isNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get settings request: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) {
		return nil, httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", "IDEMPOTENCY_KEY_REUSED", nil)
	}
	return &replayed{resultType: row.ResultType, resultID: row.ResultID}, nil
}

// finish stores the result in the transaction of the effect, so a rollback leaves the key free.
func (r request) finish(ctx context.Context, q *store.Queries, resultType, resultID string) error {
	if err := q.InsertSettingsRequest(ctx, store.InsertSettingsRequestParams{
		AccountID: r.accountID, IdempotencyKey: r.key, RequestHash: r.hash, ResultType: resultType, ResultID: resultID,
	}); err != nil {
		// The same key reached another lock namespace at the same time (the company access route of rbac
		// writes this table too): the other request won the primary key, so this one is a reuse (S11, D03).
		if isUniqueViolation(err, requestsPrimaryKey) {
			return httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", "IDEMPOTENCY_KEY_REUSED", nil)
		}
		return fmt.Errorf("insert settings request: %w", err)
	}
	return nil
}

// requestsPrimaryKey is the primary key of `settings_requests`: the account and the key.
const requestsPrimaryKey = "settings_requests_pkey"

// errReplayGone answers a replay whose stored result no longer exists or left the scope of the actor.
func errReplayGone() *httpx.AppError {
	return conflict("Hasil permintaan sebelumnya tidak lagi tersedia")
}
