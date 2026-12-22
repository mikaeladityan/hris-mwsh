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
	if len(accountIDs) == 0 {
		return nil
	}
	params := store.InsertNotificationParams{AccountIds: accountIDs, Title: title, Message: message}
	if link != "" {
		params.Link = pgtype.Text{String: link, Valid: true}
	}
	if err := store.New(db).InsertNotification(ctx, params); err != nil {
		return fmt.Errorf("notify: insert: %w", err)
	}
	return nil
}
