package permohonan

// Pure tests of the port readers (plan T85). The statements and the transaction are in ports_db_test.go.

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

func TestSlotOf(t *testing.T) {
	cases := []struct {
		from, to int32
		want     timeoffports.Slot
		ok       bool
	}{
		{0, 2, timeoffports.SlotFull, true},
		{0, 1, timeoffports.SlotMorning, true},
		{1, 2, timeoffports.SlotAfternoon, true},
		{1, 3, "", false},
		{0, 0, "", false},
	}
	for _, c := range cases {
		got, err := slotOf(c.from, c.to)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("slotOf(%d,%d) = %q, %v; want %q ok=%v", c.from, c.to, got, err, c.want, c.ok)
		}
	}
}

func claimRow(employee string, d time.Time, code string, from, to int32, excuses bool) store.ReadTimeOffForDatesRow {
	return store.ReadTimeOffForDatesRow{
		EmployeeID: employee, WorkDate: pgtype.Date{Time: d, Valid: true}, TypeCode: code, TypeName: "Name " + code,
		SlotFrom: from, SlotTo: to, ExcusesAttendance: excuses,
	}
}

// Two half-day claims on one date give two entries, in the order of the rows. A row of a pair that was not asked for
// is dropped: the statement reads a superset of employees and dates.
func TestGroupClaimsTwoHalfDays(t *testing.T) {
	d := time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC)
	other := time.Date(2027, time.January, 19, 0, 0, 0, 0, time.UTC)
	asked := []timeoffports.EmployeeDate{{EmployeeID: "e1", Date: d}, {EmployeeID: "e2", Date: other}}
	rows := []store.ReadTimeOffForDatesRow{
		claimRow("e1", d, "ANNUAL", 0, 1, true),
		claimRow("e1", d, "UNPAID", 1, 2, false),
		claimRow("e1", other, "ANNUAL", 0, 2, true), // e1 was asked for d only
		claimRow("e2", d, "ANNUAL", 0, 2, true),     // e2 was asked for other only
	}
	got, err := groupClaims(rows, asked)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("pairs = %d, want 1: %v", len(got), got)
	}
	claims := got[asked[0]]
	if len(claims) != 2 {
		t.Fatalf("claims = %v, want 2", claims)
	}
	if claims[0].Slot != timeoffports.SlotMorning || claims[0].TypeCode != "ANNUAL" || !claims[0].ExcusesAttendance {
		t.Errorf("first claim = %+v", claims[0])
	}
	if claims[1].Slot != timeoffports.SlotAfternoon || claims[1].TypeCode != "UNPAID" || claims[1].ExcusesAttendance || claims[1].TypeName != "Name UNPAID" {
		t.Errorf("second claim = %+v", claims[1])
	}
}

// The map is keyed by the pair as the caller sent it, whatever the zone or the clock of its date value.
func TestGroupClaimsKeyIsTheCallerPair(t *testing.T) {
	jakarta := time.FixedZone("WIB", 7*3600)
	asked := timeoffports.EmployeeDate{EmployeeID: "e1", Date: time.Date(2027, time.January, 18, 0, 0, 0, 0, jakarta)}
	rows := []store.ReadTimeOffForDatesRow{claimRow("e1", time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC), "ANNUAL", 0, 2, true)}
	got, err := groupClaims(rows, []timeoffports.EmployeeDate{asked})
	if err != nil {
		t.Fatal(err)
	}
	if len(got[asked]) != 1 {
		t.Fatalf("got %v", got)
	}
}

// T85 (s8-F3): the same pair sent twice, with one claim, gives exactly one entry.
func TestGroupClaimsDuplicatePair(t *testing.T) {
	d := time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC)
	p := timeoffports.EmployeeDate{EmployeeID: "e1", Date: d}
	got, err := groupClaims([]store.ReadTimeOffForDatesRow{claimRow("e1", d, "ANNUAL", 0, 1, true)}, []timeoffports.EmployeeDate{p, p})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[p]) != 1 {
		t.Fatalf("got %v, want one entry with one claim", got)
	}
}

func TestGroupClaimsBadSlot(t *testing.T) {
	d := time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC)
	rows := []store.ReadTimeOffForDatesRow{claimRow("e1", d, "ANNUAL", 3, 5, true)}
	if _, err := groupClaims(rows, []timeoffports.EmployeeDate{{EmployeeID: "e1", Date: d}}); err == nil {
		t.Fatal("want an error for a slot outside the three known ranges")
	}
}
