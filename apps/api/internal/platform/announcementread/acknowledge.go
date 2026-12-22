package announcementread

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// CodeVersionNotCurrent is the 409 code of an acknowledgement that names an old version, an expired version, a
// version that needs no acknowledgement, or another hash (BR15).
const CodeVersionNotCurrent = "VERSION_NOT_CURRENT"

const msgVersionNotCurrent = "Pengumuman ini sudah diperbarui"

// CurrentVersion is the detail of the 409: the visible version of the announcement (BR15).
type CurrentVersion struct {
	VersionID     string `json:"current_version_id"`
	VersionNumber int    `json:"current_version_number"`
	Status        string `json:"current_version_status"`
}

// AckInput is the body of the acknowledge route: the exact version and its hash, and nothing else (AC30).
type AckInput struct {
	VersionID   string
	ContentHash string
}

// Acknowledgement is the row of one recipient for one version. Created is true for the first request and false for a
// repeat (the route answers 201 and 200).
type Acknowledgement struct {
	ID             string
	AnnouncementID string
	VersionID      string
	ContentHash    string
	AcknowledgedAt time.Time
	Created        bool
}

// visibleOrNotFound reads the visible version. It answers 404 when there is none or the latest one is ARCHIVED.
func visibleOrNotFound(ctx context.Context, q *store.Queries, announcementID string) error {
	_, err := visibleVersion(ctx, q, announcementID)
	return err
}

func visibleVersion(ctx context.Context, q *store.Queries, announcementID string) (store.GetVisibleVersionRow, error) {
	v, err := q.GetVisibleVersion(ctx, announcementID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && v.Status == "ARCHIVED") {
		return store.GetVisibleVersionRow{}, notFound()
	}
	return v, err
}

// currentConflict is the 409 that names the visible version. It reads the version again, after the lock, so a publish
// that finished while this request waited shows the new version and never the old one (AC25, AC47).
func currentConflict(ctx context.Context, q *store.Queries, announcementID string) error {
	v, err := visibleVersion(ctx, q, announcementID)
	if err != nil {
		return err
	}
	return httpx.Conflict(msgVersionNotCurrent, CodeVersionNotCurrent,
		CurrentVersion{VersionID: v.ID, VersionNumber: int(v.Number), Status: v.Status})
}

// Acknowledge records that the employee of the token account read the exact version (api.md #19, flow.md →
// Acknowledge). The employee comes from the token account and the recipient row from the announcement id, so no
// request value names a person (BR17). The context holds the request user, who owns the activity line (S02).
//
//   - No employee, no own recipient row, and no visible version: 404 (AC32).
//   - The recipient already has a row for the version id: the same hash gives that row with Created false, also when a
//     newer version exists or the version expired (BR16); another hash gives 409.
//   - Otherwise the version must be PUBLISHED, require acknowledgement, and have the hash; else 409 that names the
//     visible version (AC25 to AC27).
//   - A repeat or a lost race re-reads the existing row and compares its hash and account (L393, AC28).
func (s *Service) Acknowledge(ctx context.Context, accountID, announcementID string, in AckInput) (Acknowledgement, error) {
	var out Acknowledgement
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := store.New(tx)
		emp, ok, err := employeeOf(ctx, tx, accountID)
		if err != nil {
			return err
		}
		if !ok {
			return notFound()
		}
		recipientID, err := q.GetOwnRecipient(ctx, store.GetOwnRecipientParams{AnnouncementID: announcementID, EmployeeID: emp.id})
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return err
		}
		// An announcement with no visible version is not readable, so it answers the same 404 (AC32).
		if err := visibleOrNotFound(ctx, q, announcementID); err != nil {
			return err
		}

		// A repeat: the row of this recipient for the version id answers first, also for an old or expired version.
		existing, err := q.GetOwnAcknowledgement(ctx, store.GetOwnAcknowledgementParams{RecipientID: recipientID, VersionID: in.VersionID})
		switch {
		case err == nil:
			if existing.ContentHash != in.ContentHash {
				return currentConflict(ctx, q, announcementID)
			}
			out = ackOf(existing.ID, existing.AnnouncementID, existing.VersionID, existing.ContentHash, existing.AcknowledgedAt.Time, false)
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}

		// The lock comes before the status check: a publish that supersedes the version either finished before this
		// read (the status is SUPERSEDED, so 409) or waits until this transaction commits.
		version, err := q.LockVersionForShare(ctx, store.LockVersionForShareParams{ID: in.VersionID, AnnouncementID: announcementID})
		if errors.Is(err, pgx.ErrNoRows) {
			return currentConflict(ctx, q, announcementID)
		}
		if err != nil {
			return err
		}
		if version.Status != "PUBLISHED" || !version.AckRequired || version.ContentHash != in.ContentHash {
			return currentConflict(ctx, q, announcementID)
		}

		row, err := q.InsertAcknowledgement(ctx, store.InsertAcknowledgementParams{
			AnnouncementID: announcementID, VersionID: version.ID, RecipientID: recipientID,
			EmployeeID: emp.id, AccountID: accountID, ContentHash: version.ContentHash,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// A parallel request inserted the row first. The loser re-reads it and compares; a difference is an error.
			prior, err := q.GetOwnAcknowledgement(ctx, store.GetOwnAcknowledgementParams{RecipientID: recipientID, VersionID: version.ID})
			if err != nil {
				return fmt.Errorf("announcementread: re-read the acknowledgement after a conflict: %w", err)
			}
			if prior.AccountID != accountID {
				return fmt.Errorf("announcementread: the acknowledgement of recipient %s belongs to another account", recipientID)
			}
			if prior.ContentHash != in.ContentHash {
				return currentConflict(ctx, q, announcementID)
			}
			out = ackOf(prior.ID, prior.AnnouncementID, prior.VersionID, prior.ContentHash, prior.AcknowledgedAt.Time, false)
			return nil
		}
		if err != nil {
			return err
		}
		out = ackOf(row.ID, row.AnnouncementID, row.VersionID, row.ContentHash, row.AcknowledgedAt.Time, true)
		// The line holds the employee number and the version number only (BR25, AC44).
		return s.activity.LogTx(ctx, tx, activity.Create, fmt.Sprintf("Karyawan %s mengakui pengumuman versi %d", emp.number, version.Number))
	})
	if err != nil {
		return Acknowledgement{}, err
	}
	return out, nil
}

func ackOf(id, announcementID, versionID, hash string, at time.Time, created bool) Acknowledgement {
	return Acknowledgement{ID: id, AnnouncementID: announcementID, VersionID: versionID, ContentHash: hash, AcknowledgedAt: at, Created: created}
}
