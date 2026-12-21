package me

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/storage"
)

// isoMillis is the form of `Date.toISOString()` of the TypeScript API.
const isoMillis = "2006-01-02T15:04:05.000Z"

// newKey makes the object key of an upload: <module>/<entity>/<uuid>.<ext>. A test replaces it.
var newKey = storage.GenerateKey

// service holds the logic of every me route. A function that writes more than once runs in one
// transaction (D14); a single write maps its database error here.
type service struct {
	pool     *pgxpool.Pool
	tokens   *platformauth.Tokens
	storage  deps.Storage
	presign  time.Duration
	now      func() time.Time
	log      *slog.Logger
	actAs    *rbac.ActAsStore
	activity *activity.Writer
}

func newService(d deps.Deps) *service {
	s := &service{
		pool:    d.Pool,
		tokens:  d.Tokens,
		storage: d.Storage,
		presign: time.Duration(d.Config.S3PresignedTTLSec) * time.Second,
		now:     d.Now,
		log:     d.Logger,
		actAs:   rbac.NewActAsStore(d.Redis),
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	s.activity = activity.New(d.Pool, s.log)
	return s
}

func (s *service) q() *store.Queries { return store.New(s.pool) }

func accountNotFound() error { return httpx.Unauthorized("Account not found", "") }

func notFound(message string) error { return httpx.NotFound(message, "") }

// iso is a `timestamp` column (the UTC wall clock) in the form of Date.toISOString().
func iso(t pgtype.Timestamp) string { return t.Time.UTC().Format(isoMillis) }

func utc(t pgtype.Timestamp) time.Time { return t.Time.UTC() }

func optString(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func textOf(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }

// alloc points *p at a new zero value. It fills the anonymous struct types of the generated contract.
func alloc[T any](p **T) { *p = new(T) }

// fields is a JSON object with the presence of each key kept: an absent key leaves a column alone, a null
// clears it. The request validator checked the types already.
type fields map[string]json.RawMessage

func (f fields) text(name string) (set bool, value pgtype.Text) {
	raw, ok := f[name]
	if !ok {
		return false, pgtype.Text{}
	}
	var v *string
	if err := json.Unmarshal(raw, &v); err != nil || v == nil {
		return true, pgtype.Text{}
	}
	return true, pgtype.Text{String: *v, Valid: true}
}

// str is text for a column that is not nullable: the request validator refuses a null.
func (f fields) str(name string) (set bool, value string) {
	set, v := f.text(name)
	return set, v.String
}

func pgText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func (f fields) boolean(name string) (set, value bool) {
	raw, ok := f[name]
	if !ok {
		return false, false
	}
	var v bool
	_ = json.Unmarshal(raw, &v)
	return true, v
}

// storageError is the 502 of a failed object storage call. The cause goes to the log, never to the client.
func (s *service) storageError(ctx context.Context, err error, message, code string) error {
	s.log.ErrorContext(ctx, "object storage call failed", "code", code, "error", err.Error())
	return httpx.Storage(message, code)
}

func (s *service) putObject(ctx context.Context, key string, img imageFile) error {
	if err := s.storage.Put(ctx, key, img.data, img.contentType); err != nil {
		return s.storageError(ctx, err, "Gagal mengunggah file. Coba lagi.", "S3_UPLOAD_ERROR")
	}
	return nil
}

// deleteObject removes an object that nothing references any more. A failure is logged and never fails the request.
func (s *service) deleteObject(ctx context.Context, key string) {
	if err := s.storage.Delete(context.WithoutCancel(ctx), key); err != nil {
		s.log.WarnContext(ctx, "could not delete an object", "key", key, "error", err.Error())
	}
}

func (s *service) signedURL(ctx context.Context, key string) (string, error) {
	url, err := s.storage.PresignGet(ctx, key, s.presign)
	if err != nil {
		return "", s.storageError(ctx, err, "Gagal membuat tautan file. Coba lagi.", "S3_PRESIGN_ERROR")
	}
	return url, nil
}

// userID is the profile row of the token account.
func (s *service) userID(ctx context.Context, accountID string) (string, error) {
	id, err := s.q().GetUserIDByAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", accountNotFound()
	}
	if err != nil {
		return "", fmt.Errorf("me: read user: %w", err)
	}
	return id, nil
}

// logActivity writes the entry of a write for the request user. It is fail-safe (platform/activity).
func (s *service) logActivity(ctx context.Context, kind, description string) {
	s.activity.Log(ctx, kind, description)
}
