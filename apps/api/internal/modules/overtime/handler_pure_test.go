package overtime

import (
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Pure tests of the read side of the routes (plan T61): no database.

func TestOwnCursorRoundTrip(t *testing.T) {
	start := time.Date(2027, 3, 9, 11, 0, 0, 123_000, time.UTC)
	in := ownCursor{Rank: 1, Start: start, ID: "order-1"}

	got, err := decodeOwnCursor(encodeOwnCursor(in))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Rank != in.Rank || !got.Start.Equal(in.Start) || got.ID != in.ID {
		t.Fatalf("cursor = %+v, want %+v", got, in)
	}
}

func TestOwnCursorEmptyIsFirstPage(t *testing.T) {
	got, err := decodeOwnCursor("")
	if err != nil || got.ID != "" {
		t.Fatalf("empty cursor = %+v, %v; want the first page", got, err)
	}
}

// A bad cursor is 422 (the contract of OvertimeCursor), never a 500.
func TestOwnCursorRejectsGarbage(t *testing.T) {
	for _, raw := range []string{"not-base64!!", "e30", "eyJpIjoiIn0", "bm90LWpzb24"} {
		_, err := decodeOwnCursor(raw)
		var appErr *httpx.AppError
		if !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity {
			t.Fatalf("decode %q: err = %v, want a 422 AppError", raw, err)
		}
	}
}

func TestOrderAccessOfReadsTheKeysOfTheToken(t *testing.T) {
	cases := []struct {
		name string
		user auth.User
		want OrderAccess
	}{
		{"none", auth.User{ID: "a"}, OrderAccess{}},
		{"create", auth.User{ID: "a", Perms: []string{rbac.OvertimeOrderCreate}}, OrderAccess{Create: true}},
		// One key for each case: a swap of the Approve and HRStep mapping fails both (tobo-r1-s3-F1).
		{"approve only", auth.User{ID: "a", Perms: []string{rbac.OvertimeOrderApprove}}, OrderAccess{Approve: true}},
		{"hr step only", auth.User{ID: "a", Perms: []string{rbac.OvertimeHrStepApprove}}, OrderAccess{HRStep: true}},
		{"approve and hr step", auth.User{ID: "a", Perms: []string{rbac.OvertimeOrderApprove, rbac.OvertimeHrStepApprove}}, OrderAccess{Approve: true, HRStep: true}},
		{"read", auth.User{ID: "a", Perms: []string{rbac.OvertimeRead}}, OrderAccess{Read: true}},
		{"system holds every key", auth.User{ID: "a", IsSystem: true}, OrderAccess{Create: true, Approve: true, HRStep: true, Read: true}},
		{"act-as is marked", auth.User{ID: "a", Perms: []string{rbac.OvertimeOrderCreate}, Act: &auth.Actor{}}, OrderAccess{Create: true, ActAs: true}},
	}
	for _, c := range cases {
		if got := orderAccessOf(c.user); got != c.want {
			t.Errorf("%s: access = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestOrderAccessAnyListRight(t *testing.T) {
	if (OrderAccess{ActAs: true}).anyListRight() {
		t.Error("act-as alone is no right")
	}
	for _, a := range []OrderAccess{{Create: true}, {Approve: true}, {Read: true}} {
		if !a.anyListRight() {
			t.Errorf("%+v should hold a list right", a)
		}
	}
	// HRStep alone opens the queue, not the order list (api.md: GET /orders accepts create, approve, or read).
	if (OrderAccess{HRStep: true}).anyListRight() {
		t.Error("the HR step key alone opens no order list")
	}
}

func TestZoneIndexFallsBackToUTC(t *testing.T) {
	day := time.Date(2027, 3, 9, 0, 0, 0, 0, time.UTC)
	z := zoneIndex{}
	z.put("e1", day, "Asia/Makassar")

	if got := z.of("e1", day); got != "Asia/Makassar" {
		t.Errorf("zone = %q", got)
	}
	if got := z.of("e1", day.AddDate(0, 0, 1)); got != "UTC" {
		t.Errorf("another date = %q, want UTC", got)
	}
	if got := z.of("e2", day); got != "UTC" {
		t.Errorf("another employee = %q, want UTC", got)
	}
}

// api.md → List query: the range holds at most 366 dates. 2024-01-01 to 2024-12-31 is 366 dates; to 2025-01-01 is 367
// (tobo-r1-s2-F1).
func TestCheckDateRangeHoldsAtMost366Dates(t *testing.T) {
	day := func(s string) *time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return &v
	}
	cases := []struct {
		name     string
		from, to *time.Time
		ok       bool
	}{
		{"no bound", nil, day("2024-01-01"), true},
		{"one date", day("2024-01-01"), day("2024-01-01"), true},
		{"366 dates", day("2024-01-01"), day("2024-12-31"), true},
		{"367 dates", day("2024-01-01"), day("2025-01-01"), false},
		{"from after to", day("2024-02-01"), day("2024-01-01"), false},
	}
	for _, c := range cases {
		err := checkDateRange(c.from, c.to)
		var app *httpx.AppError
		if c.ok && err != nil {
			t.Errorf("%s: %v, want accepted", c.name, err)
		}
		if !c.ok && (!errors.As(err, &app) || app.Status != http.StatusUnprocessableEntity) {
			t.Errorf("%s: %v, want a 422 AppError", c.name, err)
		}
	}
}

// S11, AC26: a replay answers from the revision that the key made, not from a later correction.
func TestRealizationViewUpToTheRevisionOfTheCommand(t *testing.T) {
	view := RealizationView{
		Row: store.GetRealizationViewRow{WorkedIntervals: []byte("[]"), ProposedMinutes: 90},
		Verifications: []store.ListVerificationViewsRow{
			{RevisionNo: 1, VerifiedMinutes: 60, Reason: "Sesuai usulan"},
			{RevisionNo: 2, VerifiedMinutes: 90, Reason: "Koreksi dari HR"},
		},
	}

	first, err := wireRealization(view.upTo(1))
	if err != nil {
		t.Fatal(err)
	}
	if first.RevisionNo != 1 || first.VerifiedMinutes == nil || *first.VerifiedMinutes != 60 || len(first.Verifications) != 1 {
		t.Fatalf("up to 1 = revision %d, minutes %v, %d rows; want 1, 60, 1 row", first.RevisionNo, first.VerifiedMinutes, len(first.Verifications))
	}
	latest, err := wireRealization(view.upTo(2))
	if err != nil {
		t.Fatal(err)
	}
	if latest.RevisionNo != 2 || *latest.VerifiedMinutes != 90 || len(latest.Verifications) != 2 {
		t.Fatalf("up to 2 = revision %d, %d rows", latest.RevisionNo, len(latest.Verifications))
	}
	if len(view.Verifications) != 2 {
		t.Fatal("upTo must not change the original view")
	}
}

func TestPageOffset(t *testing.T) {
	// tobo-r1-s32-F1: page 67108865 with take 64 is 4294967296, the first value that an int32 turns into 0.
	type pageCase struct {
		page, take int
		want       int64
	}
	cases := []pageCase{{0, 0, 0}, {1, 25, 0}, {3, 25, 50}, {2, 100, 100}, {67108865, 64, 4294967296}}
	if strconv.IntSize == 64 {
		// tobo-r2-r2-s12-F1: (page-1)*take is 2^64 here, which wraps to 0 and would show the first page. The largest offset
		// gives an empty page. tobo-r3-r3-s0-F1: the value is held in an int64 variable, so the file still compiles on a
		// 32-bit target; the case runs only where int is 64 bits.
		var hugePage int64 = 288230376151711745
		cases = append(cases, pageCase{int(hugePage), 64, 9223372036854775807})
	}
	for _, c := range cases {
		if got := pageOffset(c.page, c.take); got != c.want {
			t.Errorf("pageOffset(%d, %d) = %d, want %d", c.page, c.take, got, c.want)
		}
		if _, offset := pageWindow(c.page, c.take); offset != c.want {
			t.Errorf("pageWindow(%d, %d) offset = %d, want %d", c.page, c.take, offset, c.want)
		}
	}
}
