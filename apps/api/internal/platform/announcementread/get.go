package announcementread

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread/store"
)

// Get returns one own announcement with the text of its visible version. An account with no employee, an
// announcement that is not own, one with no visible version, and an unknown id all answer the same 404 (AC32).
func (s *Service) Get(ctx context.Context, accountID, announcementID string) (Detail, error) {
	employeeID, ok, err := s.employeeOf(ctx, accountID)
	if err != nil {
		return Detail{}, err
	}
	if !ok {
		return Detail{}, notFound()
	}
	row, err := store.New(s.db).GetOwnAnnouncement(ctx, store.GetOwnAnnouncementParams{
		Today: s.today(), EmployeeID: employeeID, AnnouncementID: announcementID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, notFound()
	}
	if err != nil {
		return Detail{}, err
	}
	return Detail{
		Item: Item{
			AnnouncementID: row.AnnouncementID,
			VersionID:      row.VersionID,
			VersionNumber:  int(row.VersionNumber),
			Title:          row.Title,
			Status:         row.Status,
			AckRequired:    row.AckRequired,
			DueDate:        optionalDate(row.DueDate),
			PublishedAt:    row.PublishedAt.Time,
			AcknowledgedAt: optionalTime(row.AcknowledgedAt),
			Pending:        row.Pending,
			Overdue:        row.Overdue,
		},
		Body:          row.Body,
		ContentHash:   row.ContentHash,
		DisplayEndsAt: row.DisplayEndsAt.Time,
	}, nil
}
