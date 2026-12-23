package announcementread_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/announcementread"
)

// walk follows next_cursor from the first page to the last and returns every item in order.
func (e *env) walk(accountID string, take int, filter string) []announcementread.Item {
	e.t.Helper()
	var all []announcementread.Item
	cursor := ""
	for i := 0; i < 100; i++ {
		page, err := e.svc.List(context.Background(), accountID, announcementread.ListInput{Cursor: cursor, Take: take, Filter: filter})
		if err != nil {
			e.t.Fatalf("List: %v", err)
		}
		all = append(all, page.Items...)
		if page.NextCursor == nil {
			return all
		}
		cursor = *page.NextCursor
	}
	e.t.Fatal("the cursor never ended")
	return nil
}

func (e *env) list(accountID string, in announcementread.ListInput) announcementread.Page {
	e.t.Helper()
	page, err := e.svc.List(context.Background(), accountID, in)
	if err != nil {
		e.t.Fatalf("List: %v", err)
	}
	return page
}

// AC37, BR20: each employee sees only the own rows, pending first and then newest first; a DRAFT, SCHEDULED, or
// ARCHIVED version is never shown; an EXPIRED version is shown and is not pending.
func TestEachEmployeeSeesOnlyOwnRowsPendingFirstThenNewest(t *testing.T) {
	e := newEnv(t)
	one, two := e.employee(), e.employee()
	at := func(h int) time.Time { return base.Add(-time.Duration(h) * time.Hour) }

	pendingOld, _ := e.published(at(3), true, nil, one)        // A: pending, oldest but first
	notRequired, _ := e.published(at(1), false, nil, one, two) // B: newest, not required
	acked, ackedVersion := e.published(at(2), true, nil, one)  // C: acknowledged
	e.acknowledge(acked, ackedVersion, one)
	expired, expiredVersion := e.published(at(4), true, nil, one) // H: EXPIRED, shown and not pending
	e.setStatus(expiredVersion, "EXPIRED")
	onlyTwo, _ := e.published(at(5), true, nil, two) // G: of the other employee

	draftOnly := e.announcement() // D
	e.draft(draftOnly, 1, true, nil)
	e.recipient(draftOnly, one)
	scheduledOnly := e.announcement() // E
	e.schedule(e.draft(scheduledOnly, 1, true, nil))
	e.recipient(scheduledOnly, one)
	archived, archivedVersion := e.published(at(6), true, nil, one) // F
	e.setStatus(archivedVersion, "EXPIRED")
	e.setStatus(archivedVersion, "ARCHIVED")

	wantIDs(t, e.list(one.accountID, announcementread.ListInput{}).Items, pendingOld, notRequired, acked, expired)
	wantIDs(t, e.list(two.accountID, announcementread.ListInput{}).Items, onlyTwo, notRequired)

	for _, item := range e.list(one.accountID, announcementread.ListInput{}).Items {
		wantPending := item.AnnouncementID == pendingOld
		if item.Pending != wantPending {
			t.Fatalf("%s: pending = %v, want %v", item.AnnouncementID, item.Pending, wantPending)
		}
		if item.AnnouncementID == expired && item.Status != "EXPIRED" {
			t.Fatalf("status = %s, want EXPIRED", item.Status)
		}
		if item.AnnouncementID == acked && item.AcknowledgedAt == nil {
			t.Fatal("an acknowledged row has no acknowledged_at")
		}
	}
	for _, hidden := range []string{draftOnly, scheduledOnly, archived} {
		for _, id := range ids(e.walk(one.accountID, 20, "")) {
			if id == hidden {
				t.Fatalf("announcement %s must not be shown", hidden)
			}
		}
	}
}

// AC54, BR29: `filter=pending` keeps only PUBLISHED versions that require acknowledgement and have no own
// acknowledgement. An EXPIRED, not-required, or acknowledged version is never returned. The cursor works with the filter.
func TestPendingFilterKeepsOnlyPendingRowsAndPagesWithTheCursor(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	var pending []string
	for i := 0; i < 5; i++ {
		id, _ := e.published(base.Add(-time.Duration(i)*time.Minute), true, nil, p)
		pending = append(pending, id)
	}
	e.published(base, false, nil, p) // not required
	acked, ackedVersion := e.published(base, true, nil, p)
	e.acknowledge(acked, ackedVersion, p)
	_, expiredVersion := e.published(base, true, nil, p)
	e.setStatus(expiredVersion, "EXPIRED")

	first := e.list(p.accountID, announcementread.ListInput{Filter: "pending", Take: 2})
	wantIDs(t, first.Items, pending[0], pending[1])
	if first.NextCursor == nil {
		t.Fatal("the first page of five has no next cursor")
	}
	all := e.walk(p.accountID, 2, "pending")
	wantIDs(t, all, pending...)
	for _, item := range all {
		if !item.Pending || item.Status != "PUBLISHED" || !item.AckRequired {
			t.Fatalf("a row of the filter is not pending: %+v", item)
		}
	}
}

// AC54: an unknown filter value answers 422 on the field `filter`.
func TestUnknownFilterAnswers422(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	for _, filter := range []string{"all", "PENDING", "acknowledged"} {
		_, err := e.svc.List(context.Background(), p.accountID, announcementread.ListInput{Filter: filter})
		wantFieldIssue(t, err, "filter")
	}
}

// AC47, BR15, AC34: while version 2 is SCHEDULED, version 1 is shown and readable. After version 2 publishes, version 2
// is shown, and a recipient who acknowledged version 1 is pending for version 2.
func TestVersionOneStaysVisibleWhileVersionTwoIsScheduled(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	id, v1 := e.published(base.Add(-time.Hour), true, nil, p)
	e.acknowledge(id, v1, p)
	v2 := e.draft(id, 2, true, nil)
	e.schedule(v2)

	page := e.list(p.accountID, announcementread.ListInput{})
	wantIDs(t, page.Items, id)
	if got := page.Items[0]; got.VersionNumber != 1 || got.VersionID != v1 || got.Pending {
		t.Fatalf("while scheduled: %+v, want version 1 and not pending", got)
	}
	detail, err := e.svc.Get(context.Background(), p.accountID, id)
	if err != nil || detail.VersionNumber != 1 || detail.VersionID != v1 {
		t.Fatalf("Get while scheduled = %+v, %v; want version 1", detail, err)
	}

	e.setStatus(v1, "SUPERSEDED")
	e.publishAt(v2, base)
	got := e.list(p.accountID, announcementread.ListInput{}).Items[0]
	if got.VersionNumber != 2 || got.VersionID != v2 || !got.Pending || got.AcknowledgedAt != nil {
		t.Fatalf("after the publish: %+v, want version 2, pending, no acknowledgement", got)
	}
}

// AC50: a feed of 25 rows with 3 pending, first fetch of 10. After an acknowledgement and a refetch from the first
// cursor, the row moves, no row repeats, and none is skipped.
func TestRefetchAfterAnAcknowledgementMovesTheRowWithoutRepeatOrSkip(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	pendingAt := map[int]bool{2: true, 11: true, 20: true}
	rows := make([]string, 25)
	versions := make([]string, 25)
	for i := range rows {
		rows[i], versions[i] = e.published(base.Add(-time.Duration(i)*time.Minute), pendingAt[i], nil, p)
	}

	first := e.list(p.accountID, announcementread.ListInput{Take: 10})
	wantIDs(t, first.Items[:3], rows[2], rows[11], rows[20])
	wantIDs(t, first.Items[3:], rows[0], rows[1], rows[3], rows[4], rows[5], rows[6], rows[7])

	e.acknowledge(rows[11], versions[11], p)
	all := e.walk(p.accountID, 10, "")
	if len(all) != 25 {
		t.Fatalf("rows = %d, want 25", len(all))
	}
	var want []string
	want = append(want, rows[2], rows[20]) // the pending rows, newest first
	for i := range rows {
		if i != 2 && i != 20 {
			want = append(want, rows[i]) // the other rows, newest first (11 is back in its place by time)
		}
	}
	wantIDs(t, all, want...)
	seen := map[string]bool{}
	for _, id := range ids(all) {
		if seen[id] {
			t.Fatalf("row %s repeats", id)
		}
		seen[id] = true
	}
}

// The order key ends in the announcement id, so rows with one `published_at` page with no repeat and no skip.
func TestRowsWithTheSamePublishTimeKeepAStableOrder(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	var want []string
	for i := 0; i < 5; i++ {
		id, _ := e.published(base, false, nil, p)
		want = append(want, id)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(want)))
	wantIDs(t, e.walk(p.accountID, 2, ""), want...)
}

// AC32: an account with no employee gets an empty list; a row that is not own is not returned.
func TestAnAccountWithNoEmployeeGetsAnEmptyList(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	e.published(base, true, nil, p)
	page := e.list(e.accountWithoutEmployee(), announcementread.ListInput{})
	if len(page.Items) != 0 || page.NextCursor != nil || page.Items == nil {
		t.Fatalf("page = %+v, want an empty non-nil list and no cursor", page)
	}
	if got := e.list("no-such-account", announcementread.ListInput{}).Items; len(got) != 0 {
		t.Fatalf("unknown account got %d rows", len(got))
	}
}

// A malformed cursor answers 422 VALIDATION_ERROR on `cursor`; a `take` outside 1 to 20 answers 422 on `take`.
func TestMalformedCursorAndTakeAnswer422(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for name, cursor := range map[string]string{
		"not base64":     "!!!",
		"not json":       enc("not json"),
		"unknown field":  enc(`{"p":1,"t":1,"i":"x","extra":1}`),
		"bad pending":    enc(`{"p":2,"t":1,"i":"x"}`),
		"empty id":       enc(`{"p":1,"t":1,"i":""}`),
		"long id":        enc(`{"p":1,"t":1,"i":"` + strings.Repeat("x", 65) + `"}`),
		"trailing value": enc(`{"p":1,"t":1,"i":"x"}{"p":1}`),
		// More() ignores a closing bracket, so these slipped past the first check (qc11-F1).
		"trailing brace":        enc(`{"p":1,"t":1,"i":"x"}}`),
		"trailing bracket":      enc(`{"p":1,"t":1,"i":"x"}]`),
		"trailing second value": enc(`{"p":0,"t":1,"i":"id"} {}`),
		"trailing text":         enc(`{"p":1,"t":1,"i":"x"} x`),
		"padded base64":         base64.URLEncoding.EncodeToString([]byte(`{"p":1,"t":1,"i":"x"}`)) + "=",
		"wrong field type":      enc(`{"p":"1","t":1,"i":"x"}`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.svc.List(context.Background(), p.accountID, announcementread.ListInput{Cursor: cursor})
			wantFieldIssue(t, err, "cursor")
		})
	}
	for _, take := range []int{-1, 21, 1000} {
		_, err := e.svc.List(context.Background(), p.accountID, announcementread.ListInput{Take: take})
		wantFieldIssue(t, err, "take")
	}
}

// `take` 0 means the default of 10; 20 is allowed.
func TestTakeDefaultsToTenAndAllowsTwenty(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	for i := 0; i < 22; i++ {
		e.published(base.Add(-time.Duration(i)*time.Minute), false, nil, p)
	}
	if got := e.list(p.accountID, announcementread.ListInput{}); len(got.Items) != 10 || got.NextCursor == nil {
		t.Fatalf("default page = %d rows, cursor %v; want 10 rows and a cursor", len(got.Items), got.NextCursor)
	}
	if got := e.list(p.accountID, announcementread.ListInput{Take: 20}); len(got.Items) != 20 || got.NextCursor == nil {
		t.Fatalf("take 20 = %d rows, cursor %v; want 20 rows and a cursor", len(got.Items), got.NextCursor)
	}
}

// The cursor holds the order key only: no employee id, no account id, no title. A cursor of another account moves the
// start inside the token account's own rows and reveals nothing.
func TestCursorHoldsNoPersonalDataAndAForeignCursorRevealsNothing(t *testing.T) {
	e := newEnv(t)
	one, two := e.employee(), e.employee()
	var ownOne []string
	for i := 0; i < 5; i++ {
		id, _ := e.published(base.Add(-time.Duration(i)*time.Minute), false, nil, one)
		ownOne = append(ownOne, id)
	}
	ownTwo, _ := e.published(base.Add(-time.Hour), false, nil, two)

	page := e.list(one.accountID, announcementread.ListInput{Take: 2})
	raw, err := base64.RawURLEncoding.DecodeString(*page.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 || fields["p"] == nil || fields["t"] == nil || fields["i"] != ownOne[1] {
		t.Fatalf("cursor = %s, want the keys p, t, i and the id of the last row", raw)
	}
	for _, secret := range []string{one.employeeID, one.accountID, "Judul", "Test Employee"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("the cursor holds %q", secret)
		}
	}

	foreign := e.list(two.accountID, announcementread.ListInput{Cursor: *page.NextCursor})
	wantIDs(t, foreign.Items, ownTwo) // the row of two is older than the cursor key; nothing of one appears
}

// AC37, BR22: `overdue` is true for a pending row whose due date passed in the business zone, and false for a due
// date of today or a later day, and for a row that is not pending.
func TestOverdueIsPendingWithAPastDueDate(t *testing.T) {
	e := newEnv(t)
	p := e.employee()
	past, _ := e.published(base.Add(-1*time.Minute), true, day("2026-12-22"), p)
	today, _ := e.published(base.Add(-2*time.Minute), true, day("2026-12-23"), p)
	future, _ := e.published(base.Add(-3*time.Minute), true, day("2026-12-24"), p)
	ackedPast, v := e.published(base.Add(-4*time.Minute), true, day("2026-12-01"), p)
	e.acknowledge(ackedPast, v, p)

	overdue := map[string]bool{}
	dueSet := map[string]bool{}
	for _, item := range e.walk(p.accountID, 20, "") {
		overdue[item.AnnouncementID] = item.Overdue
		dueSet[item.AnnouncementID] = item.DueDate != nil
	}
	want := map[string]bool{past: true, today: false, future: false, ackedPast: false}
	for id, w := range want {
		if overdue[id] != w {
			t.Fatalf("%s overdue = %v, want %v", id, overdue[id], w)
		}
		if !dueSet[id] {
			t.Fatalf("%s has no due date in the answer", id)
		}
	}
	if fmt.Sprint(len(overdue)) != "4" {
		t.Fatalf("rows = %d, want 4", len(overdue))
	}
}
