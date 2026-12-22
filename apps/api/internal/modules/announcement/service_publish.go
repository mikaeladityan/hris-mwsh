package announcement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func invalidTransition() *httpx.AppError {
	return httpx.Conflict("Status versi tidak mengizinkan perubahan ini", CodeInvalidTransition, nil)
}

// transitionRequest is the hashed payload of a publish or a schedule request.
type transitionRequest struct {
	AnnouncementID string `json:"announcement_id"`
	Number         int    `json:"number"`
	PublishAt      string `json:"publish_at,omitempty"`
}

// Publish turns a DRAFT version into PUBLISHED (api.md #8). The first publish fixes the recipients (BR8). The same
// `idempotency_key` replays the stored result (BR14); another request with that key answers 409 IDEMPOTENCY_CONFLICT.
func (s *Service) Publish(ctx context.Context, announcementID string, number int, key string) (DraftRef, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return DraftRef{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return DraftRef{}, err
	}
	req, err := newRequest(user.ID, key, actionPublish, transitionRequest{AnnouncementID: announcementID, Number: number})
	if err != nil {
		return DraftRef{}, err
	}

	var ref DraftRef
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		stored, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		// Lock step 2. A replay still passes the scope check, so a caller never reads another scope.
		header, err := lockAnnouncement(ctx, q, scope, announcementID)
		if err != nil {
			return err
		}
		if stored != nil {
			ref, err = s.replay(ctx, q, stored)
			return err
		}
		version, err := versionByNumber(ctx, q, announcementID, number)
		if err != nil {
			return err
		}
		if version.Status != store.AnnouncementVersionStatusDRAFT {
			return invalidTransition()
		}
		if err := s.publishVersion(ctx, tx, q, header, version, store.AnnouncementVersionStatusDRAFT, s.now()); err != nil {
			return err
		}
		if err := req.finish(ctx, q, announcementID, version.ID); err != nil {
			return err
		}
		ref = DraftRef{AnnouncementID: announcementID, VersionID: version.ID, Number: number}
		return s.logTx(ctx, tx, activity.Update, fmt.Sprintf("Pengumuman %s versi %d diterbitkan", announcementID, number))
	})
	return ref, err
}

// publishVersion is the shared core of an immediate publish and a scheduled publish (T22): the checks, the
// recipient snapshot, the supersede, the transition, and the notify job. The caller holds the announcement row lock
// and writes the request row and the activity line. `at` is the publish time; its business date fixes the snapshot.
func (s *Service) publishVersion(ctx context.Context, tx pgx.Tx, q *store.Queries, header store.Announcement,
	version store.AnnouncementVersion, from store.AnnouncementVersionStatus, at time.Time) error {
	if err := CheckBody(version.Body); err != nil {
		return err
	}
	displayEnds, settingsVersions, err := s.displayEnd(ctx, tx, version, at)
	if err != nil {
		return err
	}

	// BR8: 1 row means this request fixes the recipients; 0 rows is a correction of a version that was published
	// before, which keeps the stored recipients (BR10).
	claimed, err := q.ClaimRecipientSnapshot(ctx, store.ClaimRecipientSnapshotParams{
		ID: header.ID, BusinessDate: pgDate(businessDateOf(at, s.zone)),
	})
	if err != nil {
		return fmt.Errorf("claim recipient snapshot: %w", err)
	}
	if claimed == 1 {
		if err := s.fixRecipients(ctx, tx, q, header.ID, at); err != nil {
			return err
		}
	}

	if _, err := q.SupersedeCurrent(ctx, header.ID); err != nil {
		return fmt.Errorf("supersede current: %w", err)
	}
	_, err = q.TransitionVersion(ctx, store.TransitionVersionParams{
		ToStatus: store.AnnouncementVersionStatusPUBLISHED, FromStatus: from, ID: version.ID,
		PublishedAt: pgTimestamp(&at), DisplayEndsAt: pgTimestamp(&displayEnds), SettingsVersions: settingsVersions,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return invalidTransition()
	}
	if err != nil {
		return fmt.Errorf("transition version: %w", err)
	}

	// BR21: the notify job commits with the publish. A failed job never undoes the publish.
	client := s.jobsClient(ctx)
	if client == nil {
		return errors.New("announcement: the River client is not set")
	}
	if _, err := client.InsertTx(ctx, tx, NotifyArgs{AnnouncementID: header.ID, VersionID: version.ID}, nil); err != nil {
		return fmt.Errorf("insert notify job: %w", err)
	}
	return nil
}

// fixRecipients resolves the audience once and stores the recipients (BR8, AC49). No recipient answers 422
// NO_RECIPIENTS; the rollback then also undoes the claim.
func (s *Service) fixRecipients(ctx context.Context, tx pgx.Tx, q *store.Queries, announcementID string, at time.Time) error {
	audience, err := storedAudience(ctx, q, announcementID)
	if err != nil {
		return err
	}
	ids, err := s.resolveRecipients(ctx, tx, audience, *businessDateOf(at, s.zone))
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return unprocessable(CodeNoRecipients, "Sasaran tidak memiliki penerima aktif")
	}
	n, err := q.InsertRecipients(ctx, store.InsertRecipientsParams{AnnouncementID: announcementID, EmployeeIds: ids})
	if err != nil {
		return fmt.Errorf("insert recipients: %w", err)
	}
	if int(n) != len(ids) {
		return fmt.Errorf("announcement: stored %d of %d recipients", n, len(ids))
	}
	return nil
}

// displayEnd returns the end of the display window and the `settings_versions` object (BR23, DD7). A draft value
// wins and stores `{}`; with none, the Settings default days apply and its version id is stored.
func (s *Service) displayEnd(ctx context.Context, tx pgx.Tx, v store.AnnouncementVersion, at time.Time) (time.Time, []byte, error) {
	if v.DisplayEndsAt.Valid {
		if !v.DisplayEndsAt.Time.After(at) {
			return time.Time{}, nil, issue("invalid_range", "Akhir tampil harus setelah waktu terbit", "display_ends_at")
		}
		return v.DisplayEndsAt.Time, []byte("{}"), nil
	}
	days, versionID, err := s.settingIntVersion(ctx, tx, KeyDefaultDisplayDays)
	if err != nil {
		return time.Time{}, nil, err
	}
	raw, err := json.Marshal(map[string]string{fmt.Sprint(KeyDefaultDisplayDays): versionID})
	if err != nil {
		return time.Time{}, nil, err
	}
	return at.In(s.zone).AddDate(0, 0, days), raw, nil
}

// businessDateOf is the calendar date of t in the business zone.
func businessDateOf(t time.Time, zone *time.Location) *time.Time {
	y, m, d := t.In(zone).Date()
	date := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &date
}

// Schedule moves a DRAFT version to SCHEDULED (api.md #9). `publishAt` must lie in the future.
func (s *Service) Schedule(ctx context.Context, announcementID string, number int, key string, publishAt time.Time) (DraftRef, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return DraftRef{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return DraftRef{}, err
	}
	publishAt = publishAt.UTC()
	req, err := newRequest(user.ID, key, actionSchedule, transitionRequest{
		AnnouncementID: announcementID, Number: number, PublishAt: publishAt.Format(time.RFC3339Nano),
	})
	if err != nil {
		return DraftRef{}, err
	}

	var ref DraftRef
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		stored, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		if _, err := lockAnnouncement(ctx, q, scope, announcementID); err != nil {
			return err
		}
		if stored != nil {
			ref, err = s.replay(ctx, q, stored)
			return err
		}
		version, err := versionByNumber(ctx, q, announcementID, number)
		if err != nil {
			return err
		}
		if version.Status != store.AnnouncementVersionStatusDRAFT {
			return invalidTransition()
		}
		if !publishAt.After(s.now()) {
			return issue("invalid_range", "Waktu terbit harus di masa depan", "publish_at")
		}
		if err := CheckBody(version.Body); err != nil {
			return err
		}
		_, err = q.TransitionVersion(ctx, store.TransitionVersionParams{
			ToStatus: store.AnnouncementVersionStatusSCHEDULED, FromStatus: store.AnnouncementVersionStatusDRAFT,
			ID: version.ID, PublishAt: pgTimestamp(&publishAt),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidTransition()
		}
		if err != nil {
			return fmt.Errorf("transition version: %w", err)
		}
		if err := req.finish(ctx, q, announcementID, version.ID); err != nil {
			return err
		}
		ref = DraftRef{AnnouncementID: announcementID, VersionID: version.ID, Number: number}
		return s.logTx(ctx, tx, activity.Update, fmt.Sprintf("Pengumuman %s versi %d dijadwalkan", announcementID, number))
	})
	return ref, err
}

// CancelSchedule moves a SCHEDULED version back to DRAFT (api.md #10). It carries no key: a repeat finds a DRAFT
// and answers 409 INVALID_TRANSITION.
func (s *Service) CancelSchedule(ctx context.Context, announcementID string, number int) (DraftRef, error) {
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
		version, err := versionByNumber(ctx, q, announcementID, number)
		if err != nil {
			return err
		}
		_, err = q.TransitionVersion(ctx, store.TransitionVersionParams{
			ToStatus: store.AnnouncementVersionStatusDRAFT, FromStatus: store.AnnouncementVersionStatusSCHEDULED, ID: version.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidTransition()
		}
		if err != nil {
			return fmt.Errorf("transition version: %w", err)
		}
		ref = DraftRef{AnnouncementID: announcementID, VersionID: version.ID, Number: number}
		return s.logTx(ctx, tx, activity.Update, fmt.Sprintf("Jadwal pengumuman %s versi %d dibatalkan", announcementID, number))
	})
	return ref, err
}
