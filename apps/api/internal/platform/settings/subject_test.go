package settings_test

import (
	"context"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// fakeSource stands in for platform/placement, which owns the assignment query (N3). It is a dependency of
// SubjectOf, not the unit under test. The real source is tested in the placement package.
type fakeSource struct {
	placement settings.Placement
	found     bool
	askedFor  string
	askedOn   time.Time
}

func (f *fakeSource) EffectivePlacement(_ context.Context, _ store.DBTX, employeeID string, on time.Time) (settings.Placement, bool, error) {
	f.askedFor, f.askedOn = employeeID, on
	return f.placement, f.found, nil
}

// O-AC37 (BR26): the subject carries the position and the employee type of the effective assignment on the business date.
func TestO_AC37_SubjectCarriesTheEffectiveAssignmentOfTheBusinessDate(t *testing.T) {
	src := &fakeSource{found: true, placement: settings.Placement{
		CompanyID: "co1", LocationID: "loc1", DivisionID: "D", PositionID: "P", EmployeeTypeID: "T",
	}}
	on := day(2026, 5, 1)

	got, err := settings.SubjectOf(context.Background(), nil, src, "emp1", on)

	if err != nil {
		t.Fatal(err)
	}
	want := settings.Subject{EmployeeID: "emp1", CompanyID: "co1", LocationID: "loc1", DivisionID: "D", PositionID: "P", EmployeeTypeID: "T"}
	if got != want {
		t.Fatalf("subject = %+v, want %+v", got, want)
	}
	if src.askedFor != "emp1" || !src.askedOn.Equal(on) {
		t.Fatalf("source asked for %q on %v, want emp1 on %v", src.askedFor, src.askedOn, on)
	}
}

// An employee with no effective assignment still gets the employee and company levels: the other levels are skipped.
func TestSubjectOfAnEmployeeWithoutAssignmentKeepsOnlyTheEmployeeAndCompany(t *testing.T) {
	src := &fakeSource{found: true, placement: settings.Placement{CompanyID: "co1"}}

	got, err := settings.SubjectOf(context.Background(), nil, src, "emp1", day(2026, 5, 1))

	if err != nil {
		t.Fatal(err)
	}
	if want := (settings.Subject{EmployeeID: "emp1", CompanyID: "co1"}); got != want {
		t.Fatalf("subject = %+v, want %+v", got, want)
	}
}

// An unknown employee gives the employee level only, which matches no version, so the reader falls to global.
func TestSubjectOfAnUnknownEmployeeKeepsOnlyTheEmployeeLevel(t *testing.T) {
	src := &fakeSource{found: false}

	got, err := settings.SubjectOf(context.Background(), nil, src, "ghost", day(2026, 5, 1))

	if err != nil {
		t.Fatal(err)
	}
	if want := (settings.Subject{EmployeeID: "ghost"}); got != want {
		t.Fatalf("subject = %+v, want %+v", got, want)
	}
}
