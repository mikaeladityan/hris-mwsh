package me

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

const defaultNotificationTake = 50

func toNotification(r store.ListNotificationsRow) contract.ResponseNotification {
	n := contract.ResponseNotification{
		Slug: r.Slug, Type: contract.ResponseNotificationType(r.Type), Title: r.Title, Message: r.Message,
		Link: db.PtrFromText(r.Link), CreatedAt: utc(r.CreatedAt),
	}
	if r.ReadAt.Valid {
		readAt := utc(r.ReadAt)
		n.ReadAt = &readAt
	}
	return n
}

// listNotifications reads only the rows of the token account (BR32).
func (s *service) listNotifications(ctx context.Context, accountID string, page, take int) (contract.ResponseNotificationList, error) {
	rows, err := s.q().ListNotifications(ctx, store.ListNotificationsParams{AccountID: accountID, Skip: int32((page - 1) * take), Take: int32(take)}) //nolint:gosec // the handler calls httpx.CheckListWindow: page × take is at most 10 000
	if err != nil {
		return contract.ResponseNotificationList{}, fmt.Errorf("me: list notifications: %w", err)
	}
	total, err := s.q().CountNotifications(ctx, accountID)
	if err != nil {
		return contract.ResponseNotificationList{}, fmt.Errorf("me: count notifications: %w", err)
	}
	items := make([]contract.ResponseNotification, len(rows))
	for i, r := range rows {
		items[i] = toNotification(r)
	}
	return contract.ResponseNotificationList{Items: items, Total: int(total), Page: page, Take: take}, nil
}

func (s *service) countUnread(ctx context.Context, accountID string) (contract.ResponseNotificationUnreadCount, error) {
	n, err := s.q().CountUnreadNotifications(ctx, accountID)
	if err != nil {
		return contract.ResponseNotificationUnreadCount{}, fmt.Errorf("me: count unread: %w", err)
	}
	return contract.ResponseNotificationUnreadCount{UnreadCount: int(n)}, nil
}

// markNotificationRead marks one own notification read. The update carries `read_at IS NULL`, the atomic
// guard: a repeat changes nothing and the row keeps its first read_at. changed tells the caller whether to log.
// A slug outside the own rows is a 404 (AB4, AB6).
func (s *service) markNotificationRead(ctx context.Context, accountID, slug string) (n contract.ResponseNotification, changed bool, err error) {
	q := s.q()
	updated, err := q.MarkNotificationRead(ctx, store.MarkNotificationReadParams{AccountID: accountID, Slug: slug})
	if err != nil {
		return n, false, fmt.Errorf("me: mark notification read: %w", err)
	}
	row, err := q.GetNotification(ctx, store.GetNotificationParams{AccountID: accountID, Slug: slug})
	if errors.Is(err, pgx.ErrNoRows) {
		return n, false, notFound("Notifikasi tidak ditemukan")
	}
	if err != nil {
		return n, false, fmt.Errorf("me: read notification: %w", err)
	}
	return toNotification(store.ListNotificationsRow(row)), updated == 1, nil
}

// pagingValue reads a query integer that the request validator checked (type and bounds).
func pagingValue(r *http.Request, name string, fallback int) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

// strictQuery refuses a query field that the operation does not name, as the strict zod schema did.
func strictQuery(r *http.Request, allowed ...string) error {
	for name := range r.URL.Query() {
		if !slices.Contains(allowed, name) {
			return httpx.Validation("Validasi gagal", []map[string]any{
				{"code": "unrecognized_keys", "path": []any{}, "message": fmt.Sprintf("Unrecognized key: %q", name)},
			})
		}
	}
	return nil
}

func (h *handler) listNotifications(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	if err := strictQuery(r, "page", "take"); err != nil {
		return err
	}
	page, take := pagingValue(r, "page", 1), pagingValue(r, "take", defaultNotificationTake)
	if err := httpx.CheckListWindow(page, take); err != nil {
		return err
	}
	out, err := h.svc.listNotifications(r.Context(), user.ID, page, take)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) countUnreadNotifications(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, err := h.svc.countUnread(r.Context(), user.ID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) markNotificationRead(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, changed, err := h.svc.markNotificationRead(r.Context(), user.ID, r.PathValue("slug"))
	if err != nil {
		return err
	}
	// A repeat on a read row changed nothing and logs nothing.
	if changed {
		h.svc.logActivity(r.Context(), activity.Update, "Notifikasi dibaca")
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
