// Package privacynotice is the reader of the privacy notice for other modules (docs/modules/privacy-notice BR9 to
// BR11 and BR15). It answers one question: may this employee use normal attendance on this date? The attendance
// module calls it; it never imports the privacynotice module (A02, A08).
//
// The reader reads stored rows only: the published versions, their audience, the acknowledgements, and the
// Settings value of the grace days. It takes no HTTP client, opens no transaction, and takes no lock.
package privacynotice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// defaultBusinessZone is the zone of platform/config when the variable is not set.
const defaultBusinessZone = "Asia/Jakarta"

// Status is the answer of the reader for one employee on one business date (BR15).
type Status struct {
	// Required is true when a published material version binds the employee on the date (BR9).
	Required bool
	// RequiredVersionID is the id of that version. It is empty when Required is false.
	RequiredVersionID string
	// Compliant is true when attendance may go on: nothing is required, or the employee met the required version
	// (BR10), or the employee is inside the grace period (BR11). Required with Compliant false names the version
	// that the employee must acknowledge.
	Compliant bool
	// GraceEndsOn is the first business date with Compliant false: the published date of the required version plus
	// the grace days (BR11), at midnight UTC. It is set only while the grace makes the employee compliant. It is nil
	// in every other case, so a grace of 0 days never has a date.
	GraceEndsOn *time.Time
}

// Reader answers Status. One Reader serves the whole process.
type Reader struct {
	settings *settings.Reader
	zone     *time.Location
}

// New returns a Reader. settingsReader gives the grace days. zone is the business time zone
// (BUSINESS_TIME_ZONE): the published date of a version is its local date in this zone (BR11). A nil zone means
// Asia/Jakarta, the default of platform/config.
func New(settingsReader *settings.Reader, zone *time.Location) *Reader {
	if zone == nil {
		var err error
		if zone, err = time.LoadLocation(defaultBusinessZone); err != nil {
			zone = time.UTC
		}
	}
	return &Reader{settings: settingsReader, zone: zone}
}

// Status returns whether the employee may use normal attendance on the business date. Only the year, month, and
// day of businessDate count. An empty or unknown employee id is never required: an account with no employee has
// nothing to acknowledge (BR9, BR15). db may be a pool or the caller's transaction.
func (r *Reader) Status(ctx context.Context, db store.DBTX, employeeID string, businessDate time.Time) (Status, error) {
	if employeeID == "" {
		return Status{Compliant: true}, nil
	}
	date := civil(businessDate)
	where, found, err := placement.Source{}.EffectivePlacement(ctx, db, employeeID, date)
	if err != nil {
		return Status{}, fmt.Errorf("privacynotice: read placement of %s: %w", employeeID, err)
	}
	if !found {
		return Status{Compliant: true}, nil
	}

	row, err := store.New(db).GetPrivacyNoticeStatusRow(ctx, store.GetPrivacyNoticeStatusRowParams{
		Zone: r.zone.String(), BusinessDate: dateArg(date), CompanyID: where.CompanyID,
		EmployeeTypeID: where.EmployeeTypeID, EmployeeID: employeeID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Status{Compliant: true}, nil // nothing is published for this employee (BR9, BR15)
	}
	if err != nil {
		return Status{}, fmt.Errorf("privacynotice: read status of %s: %w", employeeID, err)
	}
	out := Status{Required: true, RequiredVersionID: row.VersionID}
	if row.Acknowledged {
		out.Compliant = true
		return out, nil
	}
	// BR11: an employee with an earlier acknowledgement is compliant inside [published date, published date + D).
	// A new hire with no acknowledgement has no grace.
	if !row.HasAnyAck {
		return out, nil
	}
	graceDays, err := r.graceDays(ctx, db, date)
	if err != nil {
		return Status{}, err
	}
	publishedOn := civil(row.PublishedOn.Time)
	graceEnd := publishedOn.AddDate(0, 0, graceDays)
	out.Compliant = !date.Before(publishedOn) && date.Before(graceEnd)
	if out.Compliant {
		out.GraceEndsOn = &graceEnd
	}
	return out, nil
}

// civil keeps the year, month, and day of t at midnight UTC.
func civil(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func dateArg(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// graceDays reads D on the business date. A date with no covering version means no grace: the reader never
// answers with a value from code (BR21). A value of another shape fails closed the same way.
func (r *Reader) graceDays(ctx context.Context, db store.DBTX, date time.Time) (int, error) {
	resolved, err := r.settings.Resolve(ctx, db, hrsettings.KeyPrivacyAckGraceDays, settings.Subject{}, date)
	if errors.Is(err, settings.ErrNoValue) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("privacynotice: read %s: %w", hrsettings.KeyPrivacyAckGraceDays, err)
	}
	var days int
	if err := json.Unmarshal(resolved.Value, &days); err != nil || days < 0 {
		return 0, nil
	}
	return days, nil
}
