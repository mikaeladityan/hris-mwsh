package me

import (
	"net/http"
	"testing"
)

// Plan N6: the TypeScript API wrote Date.toISOString(), so a whole minute ends in ":00.000Z".
// A Go time.Time field would write ":00Z" and change the wire format.
func TestNotificationTimestampsKeepThreeFractionDigits(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)
	mustExec(t, e.pool, `UPDATE notifications SET read_at = '2026-06-01 11:00:00' WHERE slug = 'ra'`)

	rec := e.as(e.token("reader"), http.MethodGet, notificationsPath, nil)

	wantStatus(t, rec, 200)
	items := objectOf(t, rec)["items"].([]any)
	bySlug := map[string]map[string]any{}
	for _, item := range items {
		row := item.(map[string]any)
		bySlug[row["slug"].(string)] = row
	}
	if got := bySlug["ra"]["created_at"]; got != "2026-06-01T10:00:00.000Z" {
		t.Fatalf("created_at = %v, want 2026-06-01T10:00:00.000Z", got)
	}
	if got := bySlug["ra"]["read_at"]; got != "2026-06-01T11:00:00.000Z" {
		t.Fatalf("read_at = %v, want 2026-06-01T11:00:00.000Z", got)
	}
}
