package permohonan

// Pure tests of the cancel and the cancellation (plan T47). The transaction tests are in service_cancel_db_test.go.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func claimOf(id string, date pgtype.Date, part store.PermohonanDayPart, released bool) store.PermohonanDayClaim {
	slot, err := daySlot(part)
	if err != nil {
		panic(err)
	}
	c := store.PermohonanDayClaim{ID: id, WorkDate: date, Slot: slot}
	if released {
		c.ReleasedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}
	return c
}

func wantApp(t *testing.T, err error, status int, code string) {
	t.Helper()
	var app *httpx.AppError
	if !errors.As(err, &app) || app.Status != status || (code != "" && app.Code != code) {
		t.Fatalf("error %v, want %d %s", err, status, code)
	}
}

var cancelToday = time.Date(2027, 2, 3, 0, 0, 0, 0, time.UTC)

// movedOn is a zone reader whose employee moves from one zone to another on a date (the date of the new placement).
type movedOn struct {
	validationReads
	date          time.Time
	before, after *time.Location
}

func (m movedOn) WorkZone(_ context.Context, _ string, on time.Time) (*time.Location, error) {
	if on.Before(m.date) {
		return m.before, nil
	}
	return m.after, nil
}

// An employee moves from WIB to WITA on 25 December. At 24 December 16:30 UTC the clock reads 00:30 on 25 December in
// WITA, so the business date is 25 December (BR3). A date taken from the UTC day alone picks WIB and gives 24 December,
// and a cancellation of the day that already began passes (tobp2-r1-r1-s19-F1, AC17, AC28).
func TestLocalTodayFollowsAPlacementThatBeginsOnTheLocalDate(t *testing.T) {
	wib, wita := time.FixedZone("WIB", 7*3600), time.FixedZone("WITA", 8*3600)
	move := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"just after the local midnight of the new zone", time.Date(2026, 12, 24, 16, 30, 0, 0, time.UTC), move},
		{"before the local midnight of the new zone", time.Date(2026, 12, 24, 15, 30, 0, 0, time.UTC), time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)},
		{"after the move", time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), move},
		{"before the move", time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := &service{Now: func() time.Time { return c.now }}
			s.readsFor = func(dbtx) validationReads { return movedOn{date: move, before: wib, after: wita} }
			got, err := s.localToday(context.Background(), nil, "emp")
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(c.want) {
				t.Fatalf("local today = %s, want %s", got.Format(time.DateOnly), c.want.Format(time.DateOnly))
			}
		})
	}
}

func full(y int, m time.Month, d int) cancellationDay {
	return cancellationDay{Date: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Part: store.PermohonanDayPartFULL}
}

// AC17: the days after today are chosen, in claim id order. A day that is not after today gives 422 DAY_PASSED.
func TestChooseClaims_AC17(t *testing.T) {
	claims := []store.PermohonanDayClaim{
		claimOf("c1", pgDay(2027, 2, 2), store.PermohonanDayPartFULL, false),
		claimOf("c2", pgDay(2027, 2, 4), store.PermohonanDayPartFULL, false),
		claimOf("c3", pgDay(2027, 2, 5), store.PermohonanDayPartFULL, false),
	}
	got, err := chooseClaims(claims, []cancellationDay{full(2027, 2, 5), full(2027, 2, 4)}, cancelToday)
	if err != nil || len(got) != 2 || got[0].ID != "c2" || got[1].ID != "c3" {
		t.Fatalf("claims %+v, %v, want c2 and c3", got, err)
	}
	_, err = chooseClaims(claims, []cancellationDay{full(2027, 2, 2)}, cancelToday)
	wantApp(t, err, 422, CodeDayPassed)
}

// AC17: today is not a future day.
func TestChooseClaimsTodayPassed_AC17(t *testing.T) {
	claims := []store.PermohonanDayClaim{claimOf("c1", pgDay(2027, 2, 3), store.PermohonanDayPartFULL, false)}
	_, err := chooseClaims(claims, []cancellationDay{full(2027, 2, 3)}, cancelToday)
	wantApp(t, err, 422, CodeDayPassed)
}

// A day that is not a claim of the target, a repeated day, and an empty choice are 422 validation errors.
func TestChooseClaimsRefusals(t *testing.T) {
	claims := []store.PermohonanDayClaim{claimOf("c1", pgDay(2027, 2, 4), store.PermohonanDayPartFULL, false)}
	_, err := chooseClaims(claims, []cancellationDay{full(2027, 2, 9)}, cancelToday)
	wantApp(t, err, 422, "")
	_, err = chooseClaims(claims, []cancellationDay{full(2027, 2, 4), full(2027, 2, 4)}, cancelToday)
	wantApp(t, err, 422, "")
	_, err = chooseClaims(claims, nil, cancelToday)
	wantApp(t, err, 422, "")
	// The part must match: a morning is not the claim of a full day.
	_, err = chooseClaims(claims, []cancellationDay{{Date: full(2027, 2, 4).Date, Part: store.PermohonanDayPartMORNING}}, cancelToday)
	wantApp(t, err, 422, "")
}

// A claim that is already released gives 409 at submit (api.md). A half-day pair on one date needs two entries.
func TestChooseClaimsReleasedAndHalfDays(t *testing.T) {
	claims := []store.PermohonanDayClaim{
		claimOf("c1", pgDay(2027, 2, 4), store.PermohonanDayPartMORNING, true),
		claimOf("c2", pgDay(2027, 2, 4), store.PermohonanDayPartAFTERNOON, false),
	}
	_, err := chooseClaims(claims, []cancellationDay{{Date: full(2027, 2, 4).Date, Part: store.PermohonanDayPartMORNING}}, cancelToday)
	wantApp(t, err, 409, CodeConflict)
	got, err := chooseClaims(claims, []cancellationDay{{Date: full(2027, 2, 4).Date, Part: store.PermohonanDayPartAFTERNOON}}, cancelToday)
	if err != nil || len(got) != 1 || got[0].ID != "c2" {
		t.Fatalf("claims %+v, %v, want c2", got, err)
	}
}

// AC28: one claim released or not after today fails the whole choice with 409.
func TestEnsureClaimsActive_AC28(t *testing.T) {
	ok := []store.PermohonanDayClaim{
		claimOf("c1", pgDay(2027, 2, 4), store.PermohonanDayPartFULL, false),
		claimOf("c2", pgDay(2027, 2, 5), store.PermohonanDayPartFULL, false),
	}
	if err := ensureClaimsActive(ok, cancelToday); err != nil {
		t.Fatal(err)
	}
	released := []store.PermohonanDayClaim{ok[0], claimOf("c2", pgDay(2027, 2, 5), store.PermohonanDayPartFULL, true)}
	wantApp(t, ensureClaimsActive(released, cancelToday), 409, CodeConflict)
	passed := []store.PermohonanDayClaim{claimOf("c1", pgDay(2027, 2, 3), store.PermohonanDayPartFULL, false), ok[1]}
	wantApp(t, ensureClaimsActive(passed, cancelToday), 409, CodeConflict)
	wantApp(t, ensureClaimsActive(nil, cancelToday), 409, CodeConflict)
}

// AC29: the hash covers the scope, the target, and the body. The order of the days does not matter.
func TestCancellationHash_AC29(t *testing.T) {
	a := cancellationHash("req-1", []cancellationDay{full(2027, 2, 4), full(2027, 2, 5)}, "Rencana batal")
	b := cancellationHash("req-1", []cancellationDay{full(2027, 2, 5), full(2027, 2, 4)}, "Rencana batal")
	if a != b {
		t.Fatal("the order of the days must not change the hash")
	}
	for name, other := range map[string]string{
		"other target": cancellationHash("req-2", []cancellationDay{full(2027, 2, 4), full(2027, 2, 5)}, "Rencana batal"),
		"other dates":  cancellationHash("req-1", []cancellationDay{full(2027, 2, 4), full(2027, 2, 6)}, "Rencana batal"),
		"other reason": cancellationHash("req-1", []cancellationDay{full(2027, 2, 4), full(2027, 2, 5)}, "Lain"),
		"cancel scope": cancelHash("req-1"),
	} {
		if other == a {
			t.Fatalf("%s must change the hash", name)
		}
	}
	if cancelHash("req-1") == cancelHash("req-2") {
		t.Fatal("another target must change the cancel hash")
	}

	// The day part is part of the choice: the morning and the afternoon of one date differ (tobp2-r1-r1-s23-F1).
	part := func(p store.PermohonanDayPart) string {
		return cancellationHash("req-1", []cancellationDay{{Date: full(2027, 2, 4).Date, Part: p}}, "Rencana batal")
	}
	if part(store.PermohonanDayPartMORNING) == part(store.PermohonanDayPartAFTERNOON) {
		t.Fatal("the morning and the afternoon of the same date must give two hashes")
	}
}
