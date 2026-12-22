// Package announcementread is the self-service read side of the announcement module (plan N14, A02, A08). The `me`
// module calls it, so no module imports another module. Every read starts at the own recipient rows of the employee
// of the token account (BR17, S05): no function takes an employee id from a request.
//
// The visible version of an announcement is its latest version that is PUBLISHED, EXPIRED, or ARCHIVED, and only a
// PUBLISHED or EXPIRED one is shown. A DRAFT or SCHEDULED correction is never shown (AC47).
package announcementread

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

const defaultBusinessZone = "Asia/Jakarta"

const msgNotFound = "Pengumuman tidak ditemukan"

// Service reads the own announcements and writes the own acknowledgement.
type Service struct {
	db       *pgxpool.Pool
	activity *activity.Writer
	now      func() time.Time
	zone     *time.Location
}

// New returns the Service. now is the clock (nil means time.Now). zoneName is the IANA zone of the business date
// (empty means Asia/Jakarta; platform/config checked it).
func New(db *pgxpool.Pool, log *slog.Logger, now func() time.Time, zoneName string) *Service {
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
	return &Service{db: db, activity: activity.New(db, log), now: now, zone: zone}
}

// Item is one own row: the visible version of an announcement that the employee received. Pending is true when the
// version is PUBLISHED, requires acknowledgement, and has no own acknowledgement. Overdue is true when Pending and
// the due date is before today in the business zone.
type Item struct {
	AnnouncementID string
	VersionID      string
	VersionNumber  int
	Title          string
	Status         string
	AckRequired    bool
	DueDate        *time.Time
	PublishedAt    time.Time
	AcknowledgedAt *time.Time
	Pending        bool
	Overdue        bool
}

// Detail is an Item with the text of the version.
type Detail struct {
	Item
	Body          string
	ContentHash   string
	DisplayEndsAt time.Time
}

// today is the business date as a calendar date.
func (s *Service) today() pgtype.Date {
	y, m, d := s.now().In(s.zone).Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

func notFound() *httpx.AppError { return httpx.NotFound(msgNotFound, "") }

// employee is the employee of the token account.
type employee struct{ id, number string }

// employeeOf is the employee of the token account. An account with no employee answers (zero, false).
func employeeOf(ctx context.Context, d DBTX, accountID string) (employee, bool, error) {
	row, err := store.New(d).GetEmployeeByAccount(ctx, pgtype.Text{String: accountID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return employee{}, false, nil
	}
	if err != nil {
		return employee{}, false, err
	}
	return employee{id: row.ID, number: row.EmployeeNumber}, true, nil
}

func optionalTime(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

func optionalDate(v pgtype.Date) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}
