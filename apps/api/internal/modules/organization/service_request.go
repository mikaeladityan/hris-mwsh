package organization

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// RequestLockNamespace is the first key of the idempotency lock (D14). Rbac holds 7_301_001 to 7_301_003 and
// 7_302_001, and Settings and platform/placement share 7_303_001 (their second keys differ in meaning). This
// module takes the next free namespace, so its lock cannot collide with another hash by accident. It is
// exported for the held-lock test.
const RequestLockNamespace int32 = 7_304_001

// Result types that `organization_requests` stores (the CHECK of the table lists them).
const resultAssignment = "assignment"

// request is one write that carries an `idempotency_key` (S11). The key is lower case in the lock, the lookup,
// the stored row, and the hash (L469). The hash covers the operation and the request fields without the key,
// so the same key on another operation or body is a reuse.
type request struct {
	accountID string
	key       string
	hash      []byte
}

// newRequest builds the request identity. operation names the route and its path values, such as
// "assignment.create:<employee id>"; payload is a struct or map of the body without the key.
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

// lock takes the request lock (lock step 1). It is the first statement of the transaction that holds the
// effect, so two parallel requests with one key run one after the other: the second one finds the committed
// row of the first and replays it.
func (r request) lock(ctx context.Context, q *store.Queries) error {
	if err := q.TakeRequestLock(ctx, store.TakeRequestLockParams{
		Namespace: RequestLockNamespace, RequestKey: r.accountID + ":" + r.key,
	}); err != nil {
		return fmt.Errorf("take request lock: %w", err)
	}
	return nil
}

// peek reads the stored request. It returns nil when the key is new, and 409 IDEMPOTENCY_KEY_REUSED when the
// key was used with another operation or body. A replay returns the first result even when a rule would now
// refuse the request (L232), so the write calls it before its own guards.
func (r request) peek(ctx context.Context, q *store.Queries) (*replayed, error) {
	row, err := q.GetOrganizationRequest(ctx, store.GetOrganizationRequestParams{ActorAccountID: r.accountID, IdempotencyKey: r.key})
	if isNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get organization request: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) {
		return nil, reused()
	}
	return &replayed{resultType: row.ResultType, resultID: row.ResultID}, nil
}

// finish stores the result in the transaction of the effect, so a rollback leaves the key free.
func (r request) finish(ctx context.Context, q *store.Queries, resultType, resultID string) error {
	err := q.InsertOrganizationRequest(ctx, store.InsertOrganizationRequestParams{
		ActorAccountID: r.accountID, IdempotencyKey: r.key, RequestHash: r.hash, ResultType: resultType, ResultID: resultID,
	})
	if err != nil {
		if pgConstraint(err) == requestsPrimaryKey {
			return reused()
		}
		return fmt.Errorf("insert organization request: %w", err)
	}
	return nil
}

// requestsPrimaryKey is the primary key of `organization_requests`: the actor and the key.
const requestsPrimaryKey = "organization_requests_pkey"

func reused() *httpx.AppError {
	return httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", codeIdempotencyKeyReused, nil)
}

// errReplayGone answers a replay whose stored result no longer exists.
func errReplayGone() *httpx.AppError {
	return httpx.Conflict("Hasil permintaan sebelumnya tidak lagi tersedia", "", nil)
}
