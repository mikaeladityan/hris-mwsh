// Package notify writes notification rows for any module (ADR 0036 §5). It is module-free.
// The caller passes its transaction, so a rollback removes the notification with the change.
// Module `me` keeps the read and mark-read routes.
package notify

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// Insert writes one unread notification for each distinct account id (BR25). An empty list writes
// nothing. An empty link is stored as no link. An unknown account id fails the call.
func Insert(ctx context.Context, db store.DBTX, accountIDs []string, title, message, link string) error {
	_, err := insertRows(ctx, db, accountIDs, title, message, link)
	return err
}

// Notice is one message for a list of accounts, for InsertMany.
type Notice struct {
	AccountIDs []string
	Title      string
	Message    string
	Link       string
}

// InsertMany writes the notices in one statement (D09). It keeps the rule of Insert for each notice: one unread row for
// each distinct account id, an empty link stored as no link. An empty list writes nothing. An unknown account id fails the call.
func InsertMany(ctx context.Context, db store.DBTX, notices []Notice) error {
	params := flattenNotices(notices)
	if len(params.AccountIds) == 0 {
		return nil
	}
	if err := store.New(db).InsertNotifications(ctx, params); err != nil {
		return fmt.Errorf("notify: insert many: %w", err)
	}
	return nil
}

// flattenNotices turns the notices into the arrays of the batch statement, one element per row. An account that a notice
// lists twice gets one row for that notice, as in Insert.
func flattenNotices(notices []Notice) store.InsertNotificationsParams {
	var out store.InsertNotificationsParams
	for _, n := range notices {
		seen := make(map[string]bool, len(n.AccountIDs))
		for _, id := range n.AccountIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			out.AccountIds = append(out.AccountIds, id)
			out.Titles = append(out.Titles, n.Title)
			out.Messages = append(out.Messages, n.Message)
			out.Links = append(out.Links, n.Link)
		}
	}
	return out
}

// insertRows is Insert that also returns the ids of the new rows, in no fixed order.
func insertRows(ctx context.Context, db store.DBTX, accountIDs []string, title, message, link string) ([]string, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	params := store.InsertNotificationParams{AccountIds: accountIDs, Title: title, Message: message}
	if link != "" {
		params.Link = pgtype.Text{String: link, Valid: true}
	}
	rows, err := store.New(db).InsertNotification(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("notify: insert: %w", err)
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids, nil
}
