package permohonan

// Pure tests of the queue merge and the query rules (plan T48, AC36). The sources are fakes that keep a sorted list,
// honor `after` and `limit`, and record the largest limit they saw. No database is used.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

var errSourceDown = errors.New("source down")

type fakeQueueSource struct {
	name      string
	own       bool
	rows      []queueRow // sorted in the queue order
	failList  bool
	failCount bool
	calls     int
	maxLimit  int
}

func (f *fakeQueueSource) Name() string { return f.name }
func (f *fakeQueueSource) Own() bool    { return f.own }

func (f *fakeQueueSource) List(_ context.Context, after *approvalinbox.Position, limit int) ([]queueRow, error) {
	f.calls++
	f.maxLimit = max(f.maxLimit, limit)
	if f.failList {
		return nil, errSourceDown
	}
	var out []queueRow
	for _, r := range f.rows {
		if after != nil && !after.Precedes(r.position()) {
			continue
		}
		out = append(out, r)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (f *fakeQueueSource) Count(context.Context) (int, error) {
	if f.failCount {
		return 0, errSourceDown
	}
	return len(f.rows), nil
}

// rowsAt builds n rows of one source, the first at `start` and each next one a minute older. Ids sort by index.
func rowsAt(source string, n int, start time.Time) []queueRow {
	out := make([]queueRow, n)
	for i := range out {
		out[i] = queueRow{Source: source, Item: approvalinbox.Item{
			Kind: source, ID: fmt.Sprintf("%s-%05d", source, i), SubmittedAt: start.Add(-time.Duration(i) * time.Minute),
		}}
	}
	return out
}

func ids(rows []queueRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Item.ID
	}
	return out
}

var queueNow = time.Date(2027, time.January, 13, 12, 0, 0, 0, time.UTC)

func pageReq(page, take int) queueRequest { return queueRequest{Page: page, Take: take} }

// AC36: 25 recent permohonan items and 30 older overtime items. Page 1 holds the 25 permohonan items, page 2 the first 25
// overtime items, page 3 the last 5. The total is 55 and no item shows twice.
func TestInboxMergedOrder_AC36(t *testing.T) {
	own := &fakeQueueSource{name: sourcePermohonan, own: true, rows: rowsAt(sourcePermohonan, 25, queueNow)}
	ot := &fakeQueueSource{name: "OVERTIME_ORDER", rows: rowsAt("OVERTIME_ORDER", 30, queueNow.Add(-24*time.Hour))}
	seen := map[string]bool{}
	want := []int{25, 25, 5}
	for p, n := range want {
		got, err := mergeQueue(context.Background(), []queueSource{own, ot}, pageReq(p+1, 25))
		if err != nil || got.Partial || got.Total == nil || *got.Total != 55 || len(got.Rows) != n {
			t.Fatalf("page %d: %d rows, total %v, partial %v, %v; want %d rows and total 55", p+1, len(got.Rows), got.Total, got.Partial, err, n)
		}
		for _, r := range got.Rows {
			if seen[r.Item.ID] {
				t.Fatalf("item %s shows twice", r.Item.ID)
			}
			seen[r.Item.ID] = true
			if p == 0 && r.Source != sourcePermohonan || p == 1 && r.Source != "OVERTIME_ORDER" {
				t.Fatalf("page %d holds %s", p+1, r.Source)
			}
		}
	}
	if len(seen) != 55 {
		t.Fatalf("%d distinct items, want 55", len(seen))
	}
}

// AC36: two items of the same instant sort by source name (OVERTIME_ORDER first), then by id, on every page.
func TestInboxTieOrder_AC36(t *testing.T) {
	a := rowsAt(sourcePermohonan, 3, queueNow)
	b := rowsAt("OVERTIME_ORDER", 3, queueNow)
	own := &fakeQueueSource{name: sourcePermohonan, own: true, rows: a}
	ot := &fakeQueueSource{name: "OVERTIME_ORDER", rows: b}
	var all []string
	for p := 1; p <= 3; p++ {
		got, err := mergeQueue(context.Background(), []queueSource{own, ot}, pageReq(p, 2))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, ids(got.Rows)...)
	}
	want := []string{"OVERTIME_ORDER-00000", "PERMOHONAN-00000", "OVERTIME_ORDER-00001", "PERMOHONAN-00001", "OVERTIME_ORDER-00002", "PERMOHONAN-00002"}
	// The instants differ by one minute per index, so the same index ties across sources. Order inside a tie: source name.
	for i := range want {
		if all[i] != want[i] {
			t.Fatalf("order %v, want %v", all, want)
		}
	}
}

// AC36: page × take above 1,000 is 422 PAGE_TOO_DEEP before any source runs. Page 10 with take 100 is allowed.
func TestInboxPageTooDeep_AC36(t *testing.T) {
	if _, err := newInboxQuery(inboxInput{Page: 41, Take: 25}); err == nil {
		t.Fatal("page 41 take 25 passed")
	} else {
		appError(t, err, 422, CodePageTooDeep)
	}
	q, err := newInboxQuery(inboxInput{Page: 10, Take: 100})
	if err != nil || q.Page != 10 || q.Take != 100 {
		t.Fatalf("page 10 take 100: %+v, %v", q, err)
	}
	// A page near the limit of int must not overflow page × take into a value below the window (tobp2-r1 s37).
	for _, in := range []inboxInput{
		{Page: math.MaxInt, Take: 2}, {Page: math.MaxInt/2 + 1, Take: 2}, {Page: math.MaxInt, Take: 100}, {Page: 1001, Take: 1},
	} {
		_, err := newInboxQuery(in)
		if err == nil {
			t.Fatalf("page %d take %d passed", in.Page, in.Take)
		}
		appError(t, err, 422, CodePageTooDeep)
	}
	if q, err := newInboxQuery(inboxInput{Page: 1000, Take: 1}); err != nil || q.Page != 1000 {
		t.Fatalf("page 1000 take 1: %+v, %v", q, err)
	}
	// The sources are not called by the validation: it has no source argument. A valid cursor is accepted alone and
	// gives 422 CURSOR_AND_PAGE with a page; a broken cursor is another code (tobp2-r1 s38).
	cursor := encodeCursor(approvalinbox.Position{SubmittedAt: queueNow, Source: sourcePermohonan, ID: "id-1"})
	if q, err := newInboxQuery(inboxInput{Take: 25, Cursor: cursor}); err != nil || q.Cursor == nil || q.Page != 0 {
		t.Fatalf("a valid cursor alone: %+v, %v", q, err)
	}
	_, err = newInboxQuery(inboxInput{Page: 2, Take: 25, Cursor: cursor})
	appError(t, err, 422, "")
	var combined *httpx.AppError
	if !errors.As(err, &combined) || !hasIssue(combined, "CURSOR_AND_PAGE") {
		t.Fatalf("a cursor with a page gave %v, want the issue CURSOR_AND_PAGE", err)
	}
	if _, err := newInboxQuery(inboxInput{Take: 101}); err == nil {
		t.Fatal("take 101 passed")
	}
	from, to := day(2027, time.January, 10), day(2027, time.January, 9)
	if _, err := newInboxQuery(inboxInput{From: &from, To: &to}); err == nil {
		t.Fatal("from after to passed")
	}
	far := day(2028, time.January, 12)
	if _, err := newInboxQuery(inboxInput{From: &from, To: &far}); err == nil {
		t.Fatal("a range of more than 366 days passed")
	}
}

// AC36: 1,001 tasks wait. Page 10 take 100 shows 901 to 1,000 and gives next_cursor. The cursor reaches the 1,001st task.
// No source gets a limit above 1,000.
func TestInboxCursor1001st_AC36(t *testing.T) {
	own := &fakeQueueSource{name: sourcePermohonan, own: true, rows: rowsAt(sourcePermohonan, 1001, queueNow)}
	got, err := mergeQueue(context.Background(), []queueSource{own}, pageReq(10, 100))
	if err != nil || len(got.Rows) != 100 || got.Next == nil || got.Rows[99].Item.ID != "PERMOHONAN-00999" {
		t.Fatalf("page 10: %d rows, next %v, %v", len(got.Rows), got.Next, err)
	}
	// Page 10 with take 100 reads exactly the window and no more (S22).
	if own.maxLimit != inboxWindow {
		t.Fatalf("the page read gave the source limit %d, want %d", own.maxLimit, inboxWindow)
	}
	own.maxLimit = 0
	next, err := mergeQueue(context.Background(), []queueSource{own}, queueRequest{Take: 100, Cursor: got.Next})
	if err != nil || len(next.Rows) != 1 || next.Rows[0].Item.ID != "PERMOHONAN-01000" || next.Next != nil || next.Page != nil {
		t.Fatalf("cursor page: %v, %v", ids(next.Rows), err)
	}
	// A cursor read asks each source for take + 1 rows (api.md → /inbox): the extra row detects the last page.
	if own.maxLimit != 101 {
		t.Fatalf("the cursor read gave the source limit %d, want 101", own.maxLimit)
	}
	// The last page of a page-mode read has no cursor.
	last, err := mergeQueue(context.Background(), []queueSource{&fakeQueueSource{name: sourcePermohonan, own: true, rows: rowsAt(sourcePermohonan, 50, queueNow)}}, pageReq(2, 25))
	if err != nil || last.Next != nil {
		t.Fatalf("last page next %v, %v", last.Next, err)
	}
}

// AC36: the overtime source fails while a 10:00 overtime task exists. The page is partial, has no cursor, no total, and
// names the failed source. After the retry the 10:00 task shows and the total is 55.
func TestInboxPartialNoCursor_AC36(t *testing.T) {
	own := &fakeQueueSource{name: sourcePermohonan, own: true, rows: rowsAt(sourcePermohonan, 25, queueNow.Add(-3*time.Hour))}
	ot := &fakeQueueSource{name: "OVERTIME_ORDER", rows: rowsAt("OVERTIME_ORDER", 30, queueNow.Add(-2*time.Hour)), failList: true, failCount: true}
	got, err := mergeQueue(context.Background(), []queueSource{own, ot}, pageReq(1, 10))
	if err != nil || !got.Partial || got.Next != nil || got.Total != nil || len(got.Failed) != 1 || got.Failed[0] != "OVERTIME_ORDER" || len(got.Rows) != 10 {
		t.Fatalf("partial page: %+v, %v", got, err)
	}
	ot.failList, ot.failCount = false, false
	got, err = mergeQueue(context.Background(), []queueSource{own, ot}, pageReq(1, 10))
	if err != nil || got.Partial || got.Total == nil || *got.Total != 55 || got.Next == nil || got.Rows[0].Source != "OVERTIME_ORDER" {
		t.Fatalf("retry: %+v, %v", got, err)
	}
}

// AC36: only ListWaiting fails and every count succeeds. The page is still partial and the total is nil.
func TestInboxOnlyListWaitingFails_AC36(t *testing.T) {
	own := &fakeQueueSource{name: sourcePermohonan, own: true, rows: rowsAt(sourcePermohonan, 25, queueNow)}
	ot := &fakeQueueSource{name: "OVERTIME_ORDER", rows: rowsAt("OVERTIME_ORDER", 30, queueNow), failList: true}
	got, err := mergeQueue(context.Background(), []queueSource{own, ot}, pageReq(1, 25))
	if err != nil || !got.Partial || got.Total != nil || got.Next != nil {
		t.Fatalf("got %+v, %v: want partial with no total and no cursor", got, err)
	}
	// Only the count fails: also partial.
	ot.failList, ot.failCount = false, true
	got, err = mergeQueue(context.Background(), []queueSource{own, ot}, pageReq(1, 25))
	if err != nil || !got.Partial || got.Total != nil || got.Next != nil {
		t.Fatalf("count failure: %+v, %v: want partial, no total, no cursor", got, err)
	}
}

// AC36: the page boundary sits inside a group of one instant. One source holds two ids of that instant, another source
// holds one. Following the cursor returns every item once, in the total order. A filter on the time alone would skip one.
func TestInboxCursorInsideTieGroup_AC36(t *testing.T) {
	row := func(source, id string, at time.Time) queueRow {
		return queueRow{Source: source, Item: approvalinbox.Item{Kind: source, ID: id, SubmittedAt: at}}
	}
	own := &fakeQueueSource{name: sourcePermohonan, own: true, rows: []queueRow{
		row(sourcePermohonan, "P1", queueNow), row(sourcePermohonan, "P2", queueNow), row(sourcePermohonan, "P3", queueNow.Add(-time.Minute)),
	}}
	ot := &fakeQueueSource{name: "OVERTIME_ORDER", rows: []queueRow{row("OVERTIME_ORDER", "O1", queueNow)}}
	sources := []queueSource{own, ot}

	first, err := mergeQueue(context.Background(), sources, pageReq(1, 2))
	if err != nil || first.Next == nil || fmt.Sprint(ids(first.Rows)) != "[O1 P1]" {
		t.Fatalf("first page %v next %v, %v: want [O1 P1] and a cursor inside the group", ids(first.Rows), first.Next, err)
	}
	second, err := mergeQueue(context.Background(), sources, queueRequest{Take: 2, Cursor: first.Next})
	if err != nil || fmt.Sprint(ids(second.Rows)) != "[P2 P3]" || second.Next != nil {
		t.Fatalf("second page %v next %v, %v: want [P2 P3] and no cursor", ids(second.Rows), second.Next, err)
	}
}

// An own source that fails fails the request: the rows of this module are never hidden behind a partial page.
func TestInboxOwnSourceFailureFails(t *testing.T) {
	own := &fakeQueueSource{name: sourcePermohonan, own: true, failList: true}
	if _, err := mergeQueue(context.Background(), []queueSource{own}, pageReq(1, 25)); !errors.Is(err, errSourceDown) {
		t.Fatalf("error %v, want the source error", err)
	}
}

// The cursor is opaque and round trips. A bad cursor is 422.
func TestInboxCursorRoundTrip(t *testing.T) {
	pos := approvalinbox.Position{SubmittedAt: queueNow.Add(123 * time.Millisecond), Source: "OVERTIME_ORDER", ID: "id-" + strconv.Itoa(7)}
	got, err := decodeCursor(encodeCursor(pos))
	if err != nil || !got.SubmittedAt.Equal(pos.SubmittedAt) || got.Source != pos.Source || got.ID != pos.ID {
		t.Fatalf("round trip %+v, %v", got, err)
	}
	for _, bad := range []string{"%%%", "e30", ""} {
		if _, err := decodeCursor(bad); err == nil {
			t.Fatalf("cursor %q passed", bad)
		}
	}
	_, err = newInboxQuery(inboxInput{Cursor: "%%%"})
	appError(t, err, 422, "")
}
