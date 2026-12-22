package privacynotice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// This file holds the employee side of the notice: the page of the employee (the status, the current version, the
// acknowledgement of that version) and the acknowledgement itself (BR12 to BR14). The `me` handler only calls it
// (A02, A08).

// PublishLockNamespace is the advisory lock namespace of the publish lock (registry: backend-database →
// queries.md → Lock namespace registry; second key 0). A publication takes it exclusive and an acknowledgement
// takes it shared, both until the end of their transaction (BR13, D14).
const PublishLockNamespace int32 = 7_308_005

// Employee is the employee of an account.
type Employee struct {
	ID     string
	Number string
}

// Current is the version that an employee reads and acknowledges: the latest published version of its audience,
// material or minor (BR13).
type Current struct {
	VersionID   string
	VersionNo   int
	Title       string
	Body        string
	PublishedAt time.Time
	ContentHash string
}

// Page is the answer of GET /me/privacy-notice for an account with an employee.
type Page struct {
	Status Status
	// Current is nil when no version is published for the audience of the employee.
	Current *Current
	// AcknowledgedAt is the time of the acknowledgement of Current, or nil.
	AcknowledgedAt *time.Time
}

// Ack is one acknowledgement row.
type Ack struct {
	ID        string
	VersionID string
	// VersionNo is set for a new row only, for the activity log line (BR19).
	VersionNo      int
	ContentHash    string
	AcknowledgedAt time.Time
}

// NotCurrentError is returned when the version or the hash is not the current version (BR13). Current names the
// current version; it is nil when nothing is published for the employee.
type NotCurrentError struct{ Current *Current }

func (e *NotCurrentError) Error() string {
	return "privacynotice: the version is not the current version"
}

// EmployeeOfAccount returns the employee of the account. found is false for an account with no employee (BR12).
func (r *Reader) EmployeeOfAccount(ctx context.Context, db store.DBTX, accountID string) (Employee, bool, error) {
	row, err := store.New(db).GetPrivacyNoticeEmployeeOfAccount(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Employee{}, false, nil
	}
	if err != nil {
		return Employee{}, false, fmt.Errorf("privacynotice: read employee of account: %w", err)
	}
	return Employee{ID: row.ID, Number: row.EmployeeNumber}, true, nil
}

// Page returns the status, the current version, and the acknowledgement time of the employee on the business date.
func (r *Reader) Page(ctx context.Context, db store.DBTX, employeeID string, businessDate time.Time) (Page, error) {
	status, err := r.Status(ctx, db, employeeID, businessDate)
	if err != nil {
		return Page{}, err
	}
	out := Page{Status: status}
	current, err := r.current(ctx, db, employeeID, businessDate)
	if err != nil || current == nil {
		return out, err
	}
	out.Current = current
	ack, err := store.New(db).GetPrivacyNoticeAckOfVersion(ctx, store.GetPrivacyNoticeAckOfVersionParams{
		EmployeeID: employeeID, VersionID: current.VersionID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return Page{}, fmt.Errorf("privacynotice: read acknowledgement: %w", err)
	}
	at := ack.AcknowledgedAt.Time.UTC()
	out.AcknowledgedAt = &at
	return out, nil
}

// Acknowledge records the acknowledgement of the version by the employee, in the order of BR13 and BR14:
//
//  1. A row of this employee for this version with this hash exists: return it, created false, even when a newer
//     version exists (a retry is idempotent).
//  2. The version and the hash are not the current version: *NotCurrentError.
//  3. Insert with ON CONFLICT DO NOTHING. A new row is created true; a parallel request that won the unique key
//     gives its row, created false (D14).
//
// db should be the caller's transaction: the publish lock of step 2 holds only inside one. The caller writes the activity log in the same transaction when
// created is true (BR19).
func (r *Reader) Acknowledge(ctx context.Context, db store.DBTX, employeeID, accountID, versionID, contentHash string,
	businessDate time.Time) (ack Ack, created bool, err error) {
	q := store.New(db)
	existing, err := q.GetPrivacyNoticeAckOfVersion(ctx, store.GetPrivacyNoticeAckOfVersionParams{EmployeeID: employeeID, VersionID: versionID})
	switch {
	case err == nil && existing.ContentHash == contentHash:
		return ackOf(existing.ID, existing.VersionID, existing.ContentHash, existing.AcknowledgedAt.Time), false, nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return Ack{}, false, fmt.Errorf("privacynotice: read acknowledgement: %w", err)
	}

	// BR13: wait for a publication in flight, so the check below sees its version. The lock lasts until the end of
	// the transaction; a pool as db gives no protection, so the caller passes a transaction.
	if err := q.TakePrivacyNoticePublishLockShared(ctx, PublishLockNamespace); err != nil {
		return Ack{}, false, fmt.Errorf("privacynotice: take publish lock: %w", err)
	}
	current, err := r.current(ctx, db, employeeID, businessDate)
	if err != nil {
		return Ack{}, false, err
	}
	if current == nil || current.VersionID != versionID || current.ContentHash != contentHash {
		return Ack{}, false, &NotCurrentError{Current: current}
	}

	row, err := q.InsertPrivacyNoticeAck(ctx, store.InsertPrivacyNoticeAckParams{
		EmployeeID: employeeID, VersionID: versionID, ContentHash: contentHash, AccountID: accountID,
	})
	if err == nil {
		ack = ackOf(row.ID, row.VersionID, row.ContentHash, row.AcknowledgedAt.Time)
		ack.VersionNo = current.VersionNo
		return ack, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Ack{}, false, fmt.Errorf("privacynotice: insert acknowledgement: %w", err)
	}
	// A parallel request inserted the row first. Its hash is the hash of the version, which is the hash we checked.
	won, err := q.GetPrivacyNoticeAckOfVersion(ctx, store.GetPrivacyNoticeAckOfVersionParams{EmployeeID: employeeID, VersionID: versionID})
	if err != nil {
		return Ack{}, false, fmt.Errorf("privacynotice: read the winning acknowledgement: %w", err)
	}
	return ackOf(won.ID, won.VersionID, won.ContentHash, won.AcknowledgedAt.Time), false, nil
}

// current reads the current version of the employee on the date, or nil.
func (r *Reader) current(ctx context.Context, db store.DBTX, employeeID string, businessDate time.Time) (*Current, error) {
	date := civil(businessDate)
	where, found, err := placement.Source{}.EffectivePlacement(ctx, db, employeeID, date)
	if err != nil {
		return nil, fmt.Errorf("privacynotice: read placement of %s: %w", employeeID, err)
	}
	if !found {
		return nil, nil
	}
	row, err := store.New(db).GetCurrentPrivacyNoticeVersion(ctx, store.GetCurrentPrivacyNoticeVersionParams{
		Zone: r.zone.String(), BusinessDate: dateArg(date), CompanyID: where.CompanyID, EmployeeTypeID: where.EmployeeTypeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("privacynotice: read current version of %s: %w", employeeID, err)
	}
	return &Current{
		VersionID: row.ID, VersionNo: int(row.VersionNo), Title: row.Title, Body: row.Body,
		PublishedAt: row.PublishedAt.Time.UTC(), ContentHash: row.ContentHash,
	}, nil
}

func ackOf(id, versionID, hash string, at time.Time) Ack {
	return Ack{ID: id, VersionID: versionID, ContentHash: hash, AcknowledgedAt: at.UTC()}
}
