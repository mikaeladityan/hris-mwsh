package me

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

// Ported from src/test/me/notification/notification.routes.test.ts (BR31, BR32, AB4, AB6, AC45).
// S01, S05: no requirePerm; every query reads the rows of the token account.
// Not ported here: the lib/notification tests (createNotification, notifyAccounts) belong to the
// platform helper that writes notifications, not to the me routes.

const notificationsPath = "/api/app/me/notifications"

// notificationFixture seeds the rows of the TypeScript test: reader has ra, rb, rc, rl; other has oa.
// rb and rc share one created_at, so the id breaks the tie (created_at DESC, id DESC).
func notificationFixture(e *env) {
	e.t.Helper()
	e.account("reader")
	e.account("other")
	add := func(id, slug, account, title string, minute int) {
		mustExec(e.t, e.pool, `INSERT INTO notifications (id, slug, account_id, title, message, link, created_at)
			VALUES ($1, $2, $3, $4::text, $4::text || ' message', '/me', $5)`, id, slug, account, title, time.Date(2026, 6, 1, 10, minute, 0, 0, time.UTC))
	}
	add("n1", "ra", "reader", "A", 0)
	add("n2", "rb", "reader", "B", 1)
	add("n3", "rc", "reader", "C", 1)
	add("n4", "rl", "reader", "L", 2)
	add("n5", "oa", "other", "O", 0)
}

func listSlugs(t testing.TB, items any) []string {
	t.Helper()
	var out []string
	for _, item := range items.([]any) {
		out = append(out, item.(map[string]any)["slug"].(string))
	}
	return out
}

func equalStrings(a, b []string) bool { return equalJSON(a, b) }

func TestNotificationRoutesNeedAToken(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	wantError(t, e.do(http.MethodGet, notificationsPath, nil), 401, "UnauthorizedError", "")
	wantError(t, e.do(http.MethodGet, notificationsPath+"/unread-count", nil), 401, "UnauthorizedError", "")
	wantError(t, e.do(http.MethodPost, notificationsPath+"/ra/read", nil), 401, "UnauthorizedError", "")
}

func TestListNotificationsNewestFirstThenByIDAndTakeDefaultsTo50(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	rec := e.as(e.token("reader"), http.MethodGet, notificationsPath, nil)

	wantStatus(t, rec, 200)
	data := objectOf(t, rec)
	if got := listSlugs(t, data["items"]); !equalStrings(got, []string{"rl", "rc", "rb", "ra"}) {
		t.Fatalf("slugs = %v, want [rl rc rb ra]", got)
	}
	if data["total"] != float64(4) || data["page"] != float64(1) || data["take"] != float64(50) {
		t.Fatalf("page fields = %v", data)
	}
	if _, has := data["query"]; has {
		t.Fatalf("the response has a query echo: %v", data)
	}
}

func TestListNotificationsRowCarriesTitleMessageAndLink(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	rec := e.as(e.token("reader"), http.MethodGet, notificationsPath, nil)

	row := objectOf(t, rec)["items"].([]any)[0].(map[string]any)
	if row["slug"] != "rl" || row["type"] != "GENERAL" || row["title"] != "L" || row["message"] != "L message" || row["link"] != "/me" || row["read_at"] != nil {
		t.Fatalf("row = %v", row)
	}
	if _, ok := row["created_at"].(string); !ok {
		t.Fatalf("created_at = %v", row["created_at"])
	}
}

func TestListNotificationsPagesInTheSameOrder(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)
	tok := e.token("reader")

	page1 := listSlugs(t, objectOf(t, e.as(tok, http.MethodGet, notificationsPath+"?page=1&take=2", nil))["items"])
	page2 := listSlugs(t, objectOf(t, e.as(tok, http.MethodGet, notificationsPath+"?page=2&take=2", nil))["items"])

	if !equalStrings(page1, []string{"rl", "rc"}) || !equalStrings(page2, []string{"rb", "ra"}) {
		t.Fatalf("page1 = %v, page2 = %v", page1, page2)
	}
}

// S01 exception: a token with no permission gets 200 and its own rows, not 403.
func TestListNotificationsNeedsNoPermission(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	rec := e.as(e.token("reader"), http.MethodGet, notificationsPath, nil)

	wantStatus(t, rec, 200)
	if objectOf(t, rec)["total"] != float64(4) {
		t.Fatalf("data = %v", objectOf(t, rec))
	}
}

// S05: the rows of another account are not listed.
func TestListNotificationsDoesNotListAnotherAccountsRows(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	got := listSlugs(t, objectOf(t, e.as(e.token("other"), http.MethodGet, notificationsPath, nil))["items"])

	if !equalStrings(got, []string{"oa"}) {
		t.Fatalf("slugs = %v, want [oa]", got)
	}
}

func TestListNotificationsRefusesABadTakeAndAnUnknownQueryField(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)
	tok := e.token("reader")

	wantError(t, e.as(tok, http.MethodGet, notificationsPath+"?take=0", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, e.as(tok, http.MethodGet, notificationsPath+"?take=501", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, e.as(tok, http.MethodGet, notificationsPath+"?page=0", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, e.as(tok, http.MethodGet, notificationsPath+"?account_id=other", nil), 422, "ValidationError", "VALIDATION_ERROR")
}

func TestUnreadCountCountsOwnUnreadRowsOnly(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)
	tok := e.token("reader")

	rec := e.as(tok, http.MethodGet, notificationsPath+"/unread-count", nil)
	wantStatus(t, rec, 200)
	if objectOf(t, rec)["unread_count"] != float64(4) {
		t.Fatalf("data = %v, want 4", objectOf(t, rec))
	}

	mustExec(t, e.pool, `UPDATE notifications SET read_at = now() WHERE slug = 'ra'`)

	if got := objectOf(t, e.as(tok, http.MethodGet, notificationsPath+"/unread-count", nil))["unread_count"]; got != float64(3) {
		t.Fatalf("unread_count = %v, want 3 after one is read", got)
	}
}

func readAtOf(e *env, slug string) *time.Time {
	e.t.Helper()
	return scanOne[*time.Time](e.t, e.pool, `SELECT read_at FROM notifications WHERE slug = $1`, slug)
}

func TestMarkReadSetsReadAtAnswersTheRowAndLogsOneActivity(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	rec := e.as(e.token("reader"), http.MethodPost, notificationsPath+"/ra/read", nil)

	wantStatus(t, rec, 200)
	row := objectOf(t, rec)
	if row["slug"] != "ra" || row["read_at"] == nil || readAtOf(e, "ra") == nil {
		t.Fatalf("row = %v", row)
	}
	e.wantActivity("reader@example.test", "UPDATE", "Notifikasi dibaca")
}

func TestMarkReadIsIdempotentAndLogsOnce(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)
	tok := e.token("reader")
	wantStatus(t, e.as(tok, http.MethodPost, notificationsPath+"/ra/read", nil), 200)
	first := readAtOf(e, "ra")

	rec := e.as(tok, http.MethodPost, notificationsPath+"/ra/read", nil)

	wantStatus(t, rec, 200)
	if !readAtOf(e, "ra").Equal(*first) {
		t.Fatal("a repeat changed read_at")
	}
	if len(e.activities()) != 1 {
		t.Fatalf("activity log = %+v, want one entry", e.activities())
	}
}

func TestTwoParallelMarkReadsAnswer200WithOneReadAtAndOneActivityRow(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)
	tok := e.token("reader")

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.as(tok, http.MethodPost, notificationsPath+"/rb/read", nil).Code
		}()
	}
	wg.Wait()

	if codes[0] != 200 || codes[1] != 200 || readAtOf(e, "rb") == nil {
		t.Fatalf("codes = %v", codes)
	}
	if len(e.activities()) != 1 {
		t.Fatalf("activity log = %+v, want one entry", e.activities())
	}
}

// AB6: a slug of another account is 404 and its read_at does not change.
func TestMarkReadOfAnotherAccountsSlugIs404AndChangesNothing(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	wantError(t, e.as(e.token("reader"), http.MethodPost, notificationsPath+"/oa/read", nil), 404, "NotFoundError", "")

	if readAtOf(e, "oa") != nil || len(e.activities()) != 0 {
		t.Fatal("the row of another account changed, or an entry was written")
	}
}

func TestMarkReadOfAnUnknownSlugIs404(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)

	wantError(t, e.as(e.token("reader"), http.MethodPost, notificationsPath+"/missing/read", nil), 404, "NotFoundError", "")
}

// S2-F4: page × take past the list window is a 422, not an int32 wrap and a deep OFFSET.
func TestListNotificationsRefusesAPageBeyondTheListWindow(t *testing.T) {
	e := newEnv(t)
	notificationFixture(e)
	tok := e.token("reader")

	wantError(t, e.as(tok, http.MethodGet, notificationsPath+"?page=2147483647&take=500", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantError(t, e.as(tok, http.MethodGet, notificationsPath+"?page=21&take=500", nil), 422, "ValidationError", "VALIDATION_ERROR")
	wantStatus(t, e.as(tok, http.MethodGet, notificationsPath+"?page=20&take=500", nil), 200)
}
