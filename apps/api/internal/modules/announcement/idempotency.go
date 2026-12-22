package announcement

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

const pgUniqueViolation = "23505"

// The actions of announcement_requests (the CHECK of migration 00027).
const (
	actionPublish  = "publish"
	actionSchedule = "schedule"
	actionExpire   = "expire"
	actionArchive  = "archive"
)

// request is one transition that carries an `idempotency_key` (BR14, S11). The key is lower case in the lock, the
// lookup, the stored row, and the hash. The hash covers the action and the request fields without the key, so the
// same key with another announcement, version, or time is a different request.
type request struct {
	actorID string
	key     string
	action  string
	hash    []byte
}

func newRequest(actorID, key, action string, payload any) (request, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return request{}, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(append([]byte(action+"\x00"), raw...))
	return request{actorID: actorID, key: strings.ToLower(key), action: action, hash: sum[:]}, nil
}

// begin takes the request lock (lock step 1) and reads the stored request. It is the first statement of the
// transaction that holds the effect, so two parallel requests with one key run one after the other: the second
// finds the committed row of the first and replays it. It returns nil when the key is new, the stored row for a
// replay, and 409 IDEMPOTENCY_CONFLICT when the key was used for another request (L393).
func (r request) begin(ctx context.Context, q *store.Queries) (*store.AnnouncementRequest, error) {
	if err := q.LockRequestKey(ctx, store.LockRequestKeyParams{
		Namespace: LockNamespaceRequest, RequestKey: r.actorID + ":" + r.key,
	}); err != nil {
		return nil, fmt.Errorf("take request lock: %w", err)
	}
	row, err := q.GetRequest(ctx, store.GetRequestParams{ActorAccountID: r.actorID, IdempotencyKey: r.key})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get request: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) || row.Action != r.action {
		return nil, httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", CodeIdempotencyConflict, nil)
	}
	return &row, nil
}

// finish stores the key in the transaction of the effect, so a rollback leaves the key free.
func (r request) finish(ctx context.Context, q *store.Queries, announcementID, versionID string) error {
	err := q.InsertRequest(ctx, store.InsertRequestParams{
		ActorAccountID: r.actorID, IdempotencyKey: r.key, RequestHash: r.hash, Action: r.action,
		AnnouncementID: announcementID, VersionID: versionID,
	})
	if db.ErrorCode(err) == pgUniqueViolation {
		// The request lock makes this impossible for one key; fail closed if it ever happens (D03).
		return httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", CodeIdempotencyConflict, nil)
	}
	if err != nil {
		return fmt.Errorf("insert request: %w", err)
	}
	return nil
}

// replay reads the version that a stored request acted on and returns it as the result.
func (s *Service) replay(ctx context.Context, q *store.Queries, row *store.AnnouncementRequest) (DraftRef, error) {
	v, err := q.GetVersion(ctx, store.GetVersionParams{ID: row.VersionID, AnnouncementID: row.AnnouncementID})
	if err != nil {
		return DraftRef{}, fmt.Errorf("replay: read version: %w", err)
	}
	return DraftRef{AnnouncementID: row.AnnouncementID, VersionID: v.ID, Number: int(v.Number)}, nil
}
