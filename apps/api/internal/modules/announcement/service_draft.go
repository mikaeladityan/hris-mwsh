package announcement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Limits of the text of a version (BR1, BR26). The database checks the same numbers.
const (
	maxTitleChars = 200
	maxBodyChars  = 20000
)

// codeSettingMissing is the code of the 422 that names a Settings key with no version (AC55).
const codeSettingMissing = "SETTING_NOT_SET"

// Service is the business layer of the announcement HR side (ADR 0031 §4). A function that makes two or more writes
// runs in one transaction (D03). The lock order is the one of flow.md: the announcement row, then the version row.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	reader   *settings.Reader
	// now is the clock; a test fixes it.
	now func() time.Time
	// zone is the zone of the business date (BUSINESS_TIME_ZONE).
	zone *time.Location
	// jobs inserts the notify job in the transaction of a publish (BR21). WithJobs sets it.
	jobs *river.Client[pgx.Tx]
	// pushEnabled is true when the VAPID settings are present; the notify and remind jobs then also queue Web Push.
	pushEnabled bool
}

// WithPush sets whether the notify and remind jobs queue Web Push after the in-app rows (notification BR33, BR42).
func (s *Service) WithPush(enabled bool) *Service {
	s.pushEnabled = enabled
	return s
}

// WithJobs sets the River client that a publish uses for InsertTx (ADR 0034) and returns the service.
func (s *Service) WithJobs(client *river.Client[pgx.Tx]) *Service {
	s.jobs = client
	return s
}

const defaultBusinessZone = "Asia/Jakarta"

// NewService returns the Service. now is the clock (nil means time.Now). zoneName is the IANA zone of the business
// date (empty means Asia/Jakarta; platform/config checked it). The reader resolves the Settings values.
func NewService(pool *pgxpool.Pool, log *slog.Logger, now func() time.Time, zoneName string, reader *settings.Reader) *Service {
	if now == nil {
		now = time.Now
	}
	if zoneName == "" {
		zoneName = defaultBusinessZone
	}
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.UTC
	}
	return &Service{pool: pool, log: log, activity: activity.New(pool, log), reader: reader, now: now, zone: zone}
}

// businessDate is today as a calendar date in the business zone.
func (s *Service) businessDate() time.Time {
	y, m, d := s.now().In(s.zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// settingInt reads an integer Settings value. A key with no version answers 422 that names the key: the code holds
// no default (Settings BR7, AC55).
func (s *Service) settingInt(ctx context.Context, d dbstore.DBTX, key settings.Key) (int, error) {
	n, _, err := s.settingIntVersion(ctx, d, key)
	return n, err
}

// settingIntVersion is settingInt that also returns the id of the Settings version it read (BR23).
func (s *Service) settingIntVersion(ctx context.Context, d dbstore.DBTX, key settings.Key) (int, string, error) {
	got, err := s.reader.Resolve(ctx, d, key, settings.Subject{}, s.businessDate())
	if errors.Is(err, settings.ErrNoValue) {
		return 0, "", unprocessable(codeSettingMissing, fmt.Sprintf("Parameter %s belum diatur di Pengaturan", key))
	}
	if err != nil {
		return 0, "", err
	}
	var n int
	if err := json.Unmarshal(got.Value, &n); err != nil {
		return 0, "", fmt.Errorf("announcement: read %s: %w", key, err)
	}
	return n, got.VersionID, nil
}

func (s *Service) inTx(ctx context.Context, fn func(tx pgx.Tx, q *store.Queries) error) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return fn(tx, store.New(tx)) })
}

// DraftRef names a version after a write. The handler reads the full answer through the read service (T15).
type DraftRef struct {
	AnnouncementID string
	VersionID      string
	Number         int
}

// DraftText is the text and the flags of a version (BR1).
type DraftText struct {
	Title         string
	Body          string
	AckRequired   bool
	DueDate       *time.Time
	DisplayEndsAt *time.Time
}

// CreateInput is a new announcement: its audience and its first version as a DRAFT (api.md #2).
type CreateInput struct {
	Audience Audience
	DraftText
}

// NullableTime tells "not sent" (Set false) from "set to a value or to null" (Set true; a nil Value clears).
type NullableTime struct {
	Set   bool
	Value *time.Time
}

// UpdateInput is the edit of a DRAFT version (api.md #5). A nil field is "not sent" and keeps the stored value.
type UpdateInput struct {
	Title         *string
	Body          *string
	AckRequired   *bool
	DueDate       NullableTime
	DisplayEndsAt NullableTime
	Audience      AudiencePatch
}

// validate checks the text rules of BR1, BR26, and BR28.
func (t DraftText) validate() error {
	if n := utf8.RuneCountInString(t.Title); n < 1 || n > maxTitleChars {
		return issue("invalid_length", fmt.Sprintf("Judul harus 1 sampai %d karakter", maxTitleChars), "title")
	}
	if n := utf8.RuneCountInString(t.Body); n < 1 || n > maxBodyChars {
		return issue("invalid_length", fmt.Sprintf("Isi harus 1 sampai %d karakter", maxBodyChars), "body")
	}
	if err := CheckBody(t.Body); err != nil {
		return err
	}
	if t.DueDate != nil && !t.AckRequired {
		return issue("invalid_mix", "Batas konfirmasi hanya untuk pengumuman yang wajib dikonfirmasi", "due_date")
	}
	return nil
}

func pgDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	y, m, d := t.Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func pgTimestamp(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// textOf reads the text of a stored version back into the input shape.
func textOf(v store.AnnouncementVersion) DraftText {
	t := DraftText{Title: v.Title, Body: v.Body, AckRequired: v.AckRequired}
	if v.DueDate.Valid {
		d := v.DueDate.Time
		t.DueDate = &d
	}
	if v.DisplayEndsAt.Valid {
		d := v.DisplayEndsAt.Time
		t.DisplayEndsAt = &d
	}
	return t
}

// Create makes an announcement with its audience and its first version as a DRAFT. The audience and the version are
// written in one transaction (D03); no recipient is resolved before the first publish (BR8).
func (s *Service) Create(ctx context.Context, in CreateInput) (DraftRef, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return DraftRef{}, err
	}
	audience := in.Audience.normalize()
	if err := in.validate(); err != nil {
		return DraftRef{}, err
	}
	if err := audience.checkShape(); err != nil {
		return DraftRef{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return DraftRef{}, err
	}

	var ref DraftRef
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		companies, err := s.checkScope(ctx, tx, scope, audience)
		if err != nil {
			return err
		}
		header, err := q.InsertAnnouncement(ctx, store.InsertAnnouncementParams{
			AudienceMode: audience.Mode, AllCompanies: audience.AllCompanies,
			CreatedByAccountID: user.ID, CreatedByName: user.Email,
		})
		if err != nil {
			return err
		}
		if err := insertAudience(ctx, q, header.ID, audience, companies); err != nil {
			return err
		}
		version, err := q.InsertVersion(ctx, store.InsertVersionParams{
			AnnouncementID: header.ID, Title: in.Title, Body: in.Body, AckRequired: in.AckRequired,
			DueDate: pgDate(in.DueDate), DisplayEndsAt: pgTimestamp(in.DisplayEndsAt),
		})
		if err != nil {
			return err
		}
		ref = DraftRef{AnnouncementID: header.ID, VersionID: version.ID, Number: int(version.Number)}
		return s.logTx(ctx, tx, activity.Create, fmt.Sprintf("Pengumuman %s versi %d dibuat sebagai draf", header.ID, version.Number))
	})
	return ref, err
}

// logTx writes the activity line of a mutation in the transaction of the mutation (S02, AC44). The text holds the
// announcement id and the version number only, never the title or the body.
func (s *Service) logTx(ctx context.Context, tx pgx.Tx, kind, description string) error {
	return s.activity.LogTx(ctx, tx, kind, description)
}

// lockAnnouncement takes lock step 2 of flow.md: the announcement row FOR UPDATE, after the scope check. An unknown
// id and an out-of-scope id answer the same 404.
func lockAnnouncement(ctx context.Context, q *store.Queries, scope rbac.Scope, id string) (store.Announcement, error) {
	if err := announcementInScope(ctx, q, scope, id); err != nil {
		return store.Announcement{}, err
	}
	header, err := q.GetAnnouncementForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Announcement{}, notFound(msgAnnouncementNotFound)
	}
	return header, err
}

// versionByNumber answers 404 for a number that does not exist.
func versionByNumber(ctx context.Context, q *store.Queries, announcementID string, number int) (store.AnnouncementVersion, error) {
	if number < 1 || number > math.MaxInt32 {
		return store.AnnouncementVersion{}, notFound("Versi pengumuman tidak ditemukan")
	}
	v, err := q.GetVersionByNumber(ctx, store.GetVersionByNumberParams{AnnouncementID: announcementID, Number: int32(number)})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.AnnouncementVersion{}, notFound("Versi pengumuman tidak ditemukan")
	}
	return v, err
}

func notDraft() *httpx.AppError {
	return httpx.Conflict("Hanya versi draf yang dapat diubah atau dihapus", CodeNotDraft, nil)
}

// Update edits a DRAFT version. A version that is SCHEDULED, PUBLISHED, or later answers 409 NOT_DRAFT and the text
// stays (AC1). The audience changes only before the first publish: after it, any audience field answers 409
// AUDIENCE_LOCKED (BR10).
func (s *Service) Update(ctx context.Context, announcementID string, number int, in UpdateInput) (DraftRef, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return DraftRef{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return DraftRef{}, err
	}

	var ref DraftRef
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		header, err := lockAnnouncement(ctx, q, scope, announcementID)
		if err != nil {
			return err
		}
		version, err := versionByNumber(ctx, q, announcementID, number)
		if err != nil {
			return err
		}
		if version.Status != store.AnnouncementVersionStatusDRAFT {
			return notDraft()
		}

		text := textOf(version)
		if in.Title != nil {
			text.Title = *in.Title
		}
		if in.Body != nil {
			text.Body = *in.Body
		}
		if in.AckRequired != nil {
			text.AckRequired = *in.AckRequired
		}
		if in.DueDate.Set {
			text.DueDate = in.DueDate.Value
		}
		if in.DisplayEndsAt.Set {
			text.DisplayEndsAt = in.DisplayEndsAt.Value
		}
		// A flag turned off while a due date remains is refused by validate (BR1).
		if err := text.validate(); err != nil {
			return err
		}

		if !in.Audience.empty() {
			if header.RecipientsFixedAt.Valid {
				return httpx.Conflict("Sasaran tidak dapat diubah setelah pengumuman terbit", CodeAudienceLocked, nil)
			}
			current, err := storedAudience(ctx, q, announcementID)
			if err != nil {
				return err
			}
			next := current.apply(in.Audience).normalize()
			if err := next.checkShape(); err != nil {
				return err
			}
			companies, err := s.checkScope(ctx, tx, scope, next)
			if err != nil {
				return err
			}
			if err := replaceAudience(ctx, q, announcementID, next, companies); err != nil {
				return err
			}
			if _, err := q.UpdateAnnouncementAudienceHeader(ctx, store.UpdateAnnouncementAudienceHeaderParams{
				ID: announcementID, AudienceMode: next.Mode, AllCompanies: next.AllCompanies,
			}); err != nil {
				return mapAudienceError(err)
			}
		}

		updated, err := q.UpdateVersionDraft(ctx, store.UpdateVersionDraftParams{
			ID: version.ID, Title: text.Title, Body: text.Body, AckRequired: text.AckRequired,
			DueDate: pgDate(text.DueDate), DisplayEndsAt: pgTimestamp(text.DisplayEndsAt),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return notDraft()
		}
		if err != nil {
			return err
		}
		ref = DraftRef{AnnouncementID: announcementID, VersionID: updated.ID, Number: int(updated.Number)}
		return s.logTx(ctx, tx, activity.Update, fmt.Sprintf("Pengumuman %s versi %d diubah", announcementID, updated.Number))
	})
	return ref, err
}

// Delete removes a DRAFT version. The first version removes the announcement and its audience too, because no
// recipient was ever fixed (D11). A later version (a correction) removes only itself.
func (s *Service) Delete(ctx context.Context, announcementID string, number int) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := lockAnnouncement(ctx, q, scope, announcementID); err != nil {
			return err
		}
		version, err := versionByNumber(ctx, q, announcementID, number)
		if err != nil {
			return err
		}
		if version.Status != store.AnnouncementVersionStatusDRAFT {
			return notDraft()
		}
		if n, err := q.DeleteDraftVersion(ctx, version.ID); err != nil {
			return err
		} else if n != 1 {
			return notDraft()
		}
		remaining, err := q.ListVersions(ctx, announcementID)
		if err != nil {
			return err
		}
		if len(remaining) == 0 {
			a := Audience{}
			if err := replaceAudience(ctx, q, announcementID, a, nil); err != nil {
				return err
			}
			if n, err := q.DeleteAnnouncement(ctx, announcementID); err != nil {
				return err
			} else if n != 1 {
				return notDraft()
			}
		}
		return s.logTx(ctx, tx, activity.Delete, fmt.Sprintf("Pengumuman %s versi %d dihapus", announcementID, number))
	})
}

// CreateCorrection makes a new DRAFT version of a published announcement. The text starts from the current published
// version, and the audience is the one of the announcement (BR4, BR10). It answers 409 NO_PUBLISHED_VERSION when no
// version is PUBLISHED, and 409 DRAFT_EXISTS while a DRAFT or SCHEDULED version exists.
func (s *Service) CreateCorrection(ctx context.Context, announcementID string) (DraftRef, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return DraftRef{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return DraftRef{}, err
	}

	var ref DraftRef
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if _, err := lockAnnouncement(ctx, q, scope, announcementID); err != nil {
			return err
		}
		current, err := q.GetCurrentPublishedVersion(ctx, announcementID)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.Conflict("Pengumuman belum punya versi terbit", CodeNoPublishedVersion, nil)
		}
		if err != nil {
			return err
		}
		if _, err := q.GetOpenVersion(ctx, announcementID); err == nil {
			return httpx.Conflict("Masih ada versi draf atau terjadwal", CodeDraftExists, nil)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		text := textOf(current)
		version, err := q.InsertVersion(ctx, store.InsertVersionParams{
			AnnouncementID: announcementID, Title: text.Title, Body: text.Body, AckRequired: text.AckRequired,
			DueDate: pgDate(text.DueDate), DisplayEndsAt: pgTimestamp(text.DisplayEndsAt),
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "announcement_versions_one_open_draft" {
			return httpx.Conflict("Masih ada versi draf atau terjadwal", CodeDraftExists, nil)
		}
		if err != nil {
			return err
		}
		ref = DraftRef{AnnouncementID: announcementID, VersionID: version.ID, Number: int(version.Number)}
		return s.logTx(ctx, tx, activity.Create, fmt.Sprintf("Pengumuman %s versi %d dibuat sebagai koreksi", announcementID, version.Number))
	})
	return ref, err
}
