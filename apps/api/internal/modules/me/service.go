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
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/devicesession"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/storage"
)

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
	// planned reads the own planned work (BR22); calendar lists the calendar entries of a date. The default
	// calendar answers none until the calendar module is wired (schedule plan N6).
	planned  *plannedwork.Reader
	calendar plannedwork.Calendar
	zone     *time.Location
	// defaultPassword is the password of every new account. It is compared with a new password and never
	// stored, logged, or returned (S25).
	defaultPassword string
	// policy reads the Settings parameter of the username change interval (BR59); zone (above) is the business
	// time zone of its business date.
	policy *hrsettings.Policy
	// reader resolves the Settings keys, and issuer mints the session that a password change opens (SP-BR10).
	reader *settings.Reader
	issuer devicesession.Issuer
}

func newService(d deps.Deps) *service {
	reader := settings.NewReader()
	if d.Pusher != nil && d.Pusher.Reader != nil {
		reader = d.Pusher.Reader
	}
	s := &service{
		pool:    d.Pool,
		tokens:  d.Tokens,
		storage: d.Storage,
		presign: time.Duration(d.Config.S3PresignedTTLSec) * time.Second,
		now:     d.Now,
		log:     d.Logger,
		actAs:   rbac.NewActAsStore(d.Redis),

		defaultPassword: d.Config.NewAccountDefaultPassword,
		policy:          hrsettings.NewPolicy(reader),
		zone:            pushZone(d.Config.BusinessTimeZone),
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	s.activity = activity.New(d.Pool, s.log)
	s.calendar = plannedwork.NoCalendar{}
	s.reader = settings.NewReader()
	s.issuer = devicesession.Issuer{Tokens: d.Tokens, AccessTTL: time.Duration(d.Config.AccessTokenTTLSec) * time.Second}
	s.planned = plannedwork.NewReader(plannedwork.WithSettings(s.reader), plannedwork.WithCalendar(s.calendar))
	s.zone = pushZone(d.Config.BusinessTimeZone)
	return s
}

func (s *service) q() *store.Queries { return store.New(s.pool) }

func accountNotFound() error { return httpx.Unauthorized("Account not found", "") }

// passwordIssue is one entry of `details` of a validation error: the `{ code, path, message }` shape of a zod issue.
type passwordIssue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

// checkNewPassword is the password policy of a new password (BR11, BR23, S03): the one function of
// platform/auth, then the rule that the new password is not the default password of new accounts. Each broken
// rule is one issue; the answer is 422. An empty defaultPassword skips the second rule (a test or a worker).
func checkNewPassword(next, defaultPassword string) error {
	var issues []passwordIssue
	for _, message := range platformauth.PasswordPolicyViolations(next) {
		issues = append(issues, passwordIssue{Code: "invalid_format", Path: []any{"new_password"}, Message: message})
	}
	if defaultPassword != "" && next == defaultPassword {
		issues = append(issues, passwordIssue{Code: "custom", Path: []any{"new_password"}, Message: "Password baru tidak boleh sama dengan password awal"})
	}
	if len(issues) > 0 {
		return httpx.Validation("Validasi gagal", issues)
	}
	return nil
}

func notFound(message string) error { return httpx.NotFound(message, "") }

// iso is a `timestamp` column (the UTC wall clock) in the form of Date.toISOString().
func iso(t pgtype.Timestamp) string { return jsontime.Format(t.Time) }

func utc(t pgtype.Timestamp) jsontime.Time { return jsontime.Time(t.Time.UTC()) }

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
