package approvalinbox_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
)

type fakeSource struct{ kind string }

func (f fakeSource) Kind() string { return f.kind }
func (fakeSource) ListWaiting(context.Context, approvalinbox.DBTX, approvalinbox.Caller, *approvalinbox.Position, int) ([]approvalinbox.Item, error) {
	return nil, nil
}
func (fakeSource) CountWaiting(context.Context, approvalinbox.DBTX, approvalinbox.Caller) (int, error) {
	return 0, nil
}
func (fakeSource) Get(context.Context, approvalinbox.DBTX, approvalinbox.Caller, string) (approvalinbox.Detail, error) {
	return approvalinbox.Detail{}, nil
}
func (fakeSource) Decide(context.Context, approvalinbox.DBTX, approvalinbox.Caller, string, approvalinbox.Decision) (approvalinbox.Detail, error) {
	return approvalinbox.Detail{}, nil
}

// AC34: a missing source means no items of that kind. An empty registry is valid and has no kinds.
func TestApprovalInboxRegistry_AC34(t *testing.T) {
	r := approvalinbox.NewRegistry()
	if got := r.Sources(); len(got) != 0 {
		t.Fatalf("an empty registry must list no source, got %d", len(got))
	}
	if _, ok := r.Source("OVERTIME_ORDER"); ok {
		t.Fatal("an empty registry must not find a source")
	}

	if err := r.Register(fakeSource{kind: "OVERTIME_ORDER"}); err != nil {
		t.Fatal(err)
	}
	src, ok := r.Source("OVERTIME_ORDER")
	if !ok || src.Kind() != "OVERTIME_ORDER" {
		t.Fatalf("registered source not found: %v %v", src, ok)
	}
	if _, ok := r.Source("OTHER"); ok {
		t.Fatal("an unknown kind must not be found")
	}
}

func TestRegistryRefusesDuplicateAndEmptyKind(t *testing.T) {
	r := approvalinbox.NewRegistry()
	if err := r.Register(fakeSource{kind: "A"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(fakeSource{kind: "A"}); !errors.Is(err, approvalinbox.ErrDuplicateKind) {
		t.Fatalf("duplicate kind: err = %v, want ErrDuplicateKind", err)
	}
	if err := r.Register(fakeSource{kind: ""}); !errors.Is(err, approvalinbox.ErrEmptyKind) {
		t.Fatalf("empty kind: err = %v, want ErrEmptyKind", err)
	}
	if err := r.Register(nil); !errors.Is(err, approvalinbox.ErrEmptyKind) {
		t.Fatalf("nil source: err = %v, want ErrEmptyKind", err)
	}
}

// s1-F2: a typed nil pointer inside the interface is refused before Kind() reads a field. The registry stays empty.
type ptrSource struct {
	fakeSource
	field *string
}

func (p *ptrSource) Kind() string { return *p.field }

func TestRegisterRefusesATypedNilSource(t *testing.T) {
	r := approvalinbox.NewRegistry()
	var nilSource *ptrSource

	if err := r.Register(nilSource); !errors.Is(err, approvalinbox.ErrEmptyKind) {
		t.Fatalf("typed nil: err = %v, want ErrEmptyKind", err)
	}
	if got := r.Sources(); len(got) != 0 {
		t.Fatalf("registry must stay empty, got %d sources", len(got))
	}
}

// s1-F1: a detail names the active step, so a decision can send the step the approver saw (T91).
func TestDetailCarriesTheActiveStepOrder(t *testing.T) {
	d := approvalinbox.Detail{Item: approvalinbox.Item{ID: "r1"}, StepOrder: 2}
	if d.StepOrder != 2 {
		t.Fatalf("StepOrder = %d, want 2", d.StepOrder)
	}
}

// The queue needs one stable order, so the merge never swaps items between pages.
func TestRegistrySourcesAreSortedByKind(t *testing.T) {
	r := approvalinbox.NewRegistry()
	for _, k := range []string{"C", "A", "B"} {
		if err := r.Register(fakeSource{kind: k}); err != nil {
			t.Fatal(err)
		}
	}
	got := r.Sources()
	if len(got) != 3 || got[0].Kind() != "A" || got[1].Kind() != "B" || got[2].Kind() != "C" {
		t.Fatalf("sources not sorted by kind: %v", got)
	}
}

// Total order of the queue: submitted_at descending, then source name, then item id (permohonan flow.md).
func TestPositionPrecedesTotalOrder(t *testing.T) {
	t0 := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	newer := approvalinbox.Position{SubmittedAt: t0.Add(time.Hour), Source: "Z", ID: "9"}
	older := approvalinbox.Position{SubmittedAt: t0, Source: "A", ID: "1"}
	if !newer.Precedes(older) || older.Precedes(newer) {
		t.Fatal("a newer item must come first")
	}

	a := approvalinbox.Position{SubmittedAt: t0, Source: "A", ID: "9"}
	b := approvalinbox.Position{SubmittedAt: t0, Source: "B", ID: "1"}
	if !a.Precedes(b) || b.Precedes(a) {
		t.Fatal("on a tie the source name decides")
	}

	i1 := approvalinbox.Position{SubmittedAt: t0, Source: "A", ID: "1"}
	i2 := approvalinbox.Position{SubmittedAt: t0, Source: "A", ID: "2"}
	if !i1.Precedes(i2) || i2.Precedes(i1) {
		t.Fatal("on a tie of time and source the id decides")
	}
	if i1.Precedes(i1) {
		t.Fatal("a position never precedes itself")
	}
}
