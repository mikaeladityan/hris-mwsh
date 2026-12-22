package employee

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// requestLockNamespace is the first key of the idempotency lock (D14). See the lock namespace registry (backend-database).
const requestLockNamespace int32 = 7_307_001

const pgUniqueViolation = "23505"

// request is one create that carries an `idempotency_key` (S11, BR8). The key is lower case in the lock, the
// lookup, the stored row, and the hash. The hash covers the operation and the request fields without the key.
type request struct {
	actorID string
	key     string
	hash    []byte
}

func newRequest(actorID, key, operation string, payload any) (request, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return request{}, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(append([]byte(operation+"\x00"), raw...))
	return request{actorID: actorID, key: strings.ToLower(key), hash: sum[:]}, nil
}

// begin takes the request lock (lock step 1) and reads the stored request. It is the first statement of the
// transaction that holds the effect, so two parallel requests with one key run one after the other: the second
// finds the committed row of the first and replays it. It returns "" when the key is new, the id of the stored
// employee for a replay, and 409 IDEMPOTENCY_KEY_REUSED when the key was used with another payload.
//
// The key share lock on the account of the actor comes first: the insert of the key row needs it for its foreign
// key, so every path takes the account row before the request row (D14).
func (r request) begin(ctx context.Context, q *store.Queries) (employeeID string, err error) {
	if err := q.LockActorAccount(ctx, r.actorID); err != nil {
		return "", fmt.Errorf("lock actor account: %w", err)
	}
	if err := q.TakeRequestLock(ctx, store.TakeRequestLockParams{
		Namespace: requestLockNamespace, RequestKey: r.actorID + ":" + r.key,
	}); err != nil {
		return "", fmt.Errorf("take request lock: %w", err)
	}
	row, err := q.GetCreateRequest(ctx, store.GetCreateRequestParams{ActorAccountID: r.actorID, IdempotencyKey: r.key})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get create request: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) {
		return "", httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", CodeIdempotencyReused, nil)
	}
	return row.EmployeeID, nil
}

// finish stores the key in the transaction of the effect, so a rollback leaves the key free.
func (r request) finish(ctx context.Context, q *store.Queries, employeeID string) error {
	err := q.InsertCreateRequest(ctx, store.InsertCreateRequestParams{
		ActorAccountID: r.actorID, IdempotencyKey: r.key, RequestHash: r.hash, EmployeeID: employeeID,
	})
	if db.ErrorCode(err) == pgUniqueViolation {
		// The request lock makes this impossible for one key; fail closed if it ever happens (D03).
		return httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", CodeIdempotencyReused, nil)
	}
	if err != nil {
		return fmt.Errorf("insert create request: %w", err)
	}
	return nil
}
