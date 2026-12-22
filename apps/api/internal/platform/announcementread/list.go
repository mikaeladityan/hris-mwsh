package announcementread

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// List query limits and values (api.md → Own list query). These are wire limits of the contract, not business values.
const (
	DefaultTake = 10
	MaxTake     = 20

	// FilterPending keeps the PUBLISHED versions that require acknowledgement and have no own acknowledgement (BR29).
	FilterPending = "pending"
)

// ListInput is the query of the own list. An empty Filter means no filter. A Take of zero means DefaultTake.
type ListInput struct {
	Cursor string
	Take   int
	Filter string
}

// Page is a keyset page. NextCursor is nil on the last page.
type Page struct {
	Items      []Item
	NextCursor *string
}

func queryIssue(code, message, field string) *httpx.AppError {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: code, Path: []any{field}, Message: message}})
}

// List returns the own announcements: pending acknowledgement first, then `published_at` descending, then the id
// descending. An account with no employee gets an empty page. A bad `take`, `filter`, or `cursor` answers 422.
func (s *Service) List(ctx context.Context, accountID string, in ListInput) (Page, error) {
	take := in.Take
	switch {
	case take == 0:
		take = DefaultTake
	case take < 1 || take > MaxTake:
		return Page{}, queryIssue("too_big", "take harus antara 1 dan 20", "take")
	}
	if in.Filter != "" && in.Filter != FilterPending {
		return Page{}, queryIssue("invalid_value", "filter tidak dikenal", "filter")
	}
	params := store.ListOwnAnnouncementsParams{
		Today:       s.today(),
		PendingOnly: in.Filter == FilterPending,
		RowLimit:    int32(take + 1), // one more row tells whether a next page exists
	}
	if in.Cursor != "" {
		c, ok := decodeCursor(in.Cursor)
		if !ok {
			return Page{}, queryIssue("invalid_cursor", "cursor tidak valid", "cursor")
		}
		params.HasCursor = true
		params.CursorPending = int32(c.Pending) //nolint:gosec // decodeCursor accepts only 0 or 1
		params.CursorPublishedAt = pgtype.Timestamptz{Time: c.publishedAt(), Valid: true}
		params.CursorAnnouncementID = c.ID
	}

	emp, ok, err := employeeOf(ctx, s.db, accountID)
	if err != nil {
		return Page{}, err
	}
	if !ok {
		return Page{Items: []Item{}}, nil
	}
	params.EmployeeID = emp.id
	rows, err := store.New(s.db).ListOwnAnnouncements(ctx, params)
	if err != nil {
		return Page{}, err
	}

	page := Page{Items: make([]Item, 0, min(len(rows), take))}
	for i, row := range rows {
		if i == take {
			// The extra row only proves a next page. The cursor is the order key of the last row of this page.
			last := rows[take-1]
			next := encodeCursor(cursor{Pending: boolInt(last.Pending), PublishedAt: last.PublishedAt.Time.UnixMicro(), ID: last.AnnouncementID})
			page.NextCursor = &next
			break
		}
		page.Items = append(page.Items, Item{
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
		})
	}
	return page, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
