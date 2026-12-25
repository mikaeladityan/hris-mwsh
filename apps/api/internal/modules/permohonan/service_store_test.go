package permohonan

// Pure tests of the store helpers (plan T43). They read no database. The DB tests of the store are in
// service_store_db_test.go.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
)

var referencePattern = regexp.MustCompile(`^PMH-[0-9A-F]{8}$`)

func TestPermohonanStoreRandomReferenceMatchesTheTableCheck(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		ref, err := randomReference()
		if err != nil {
			t.Fatal(err)
		}
		if !referencePattern.MatchString(ref) {
			t.Fatalf("reference %q does not match the CHECK of permohonan_requests_reference_check", ref)
		}
		seen[ref] = true
	}
	if len(seen) < 2 {
		t.Fatal("the generator returned one value 50 times")
	}
}

// fakeInserter answers ErrNoRows (a taken reference) for the first "taken" calls, then returns the row.
type fakeInserter struct {
	taken int
	err   error
	refs  []string
}

func (f *fakeInserter) InsertRequest(_ context.Context, p store.InsertRequestParams) (store.PermohonanRequest, error) {
	f.refs = append(f.refs, p.Reference)
	if f.err != nil {
		return store.PermohonanRequest{}, f.err
	}
	if len(f.refs) <= f.taken {
		return store.PermohonanRequest{}, pgx.ErrNoRows
	}
	return store.PermohonanRequest{Reference: p.Reference}, nil
}

func counterReference() func() (string, error) {
	n := 0
	return func() (string, error) {
		n++
		return fmt.Sprintf("PMH-%08X", n), nil
	}
}

func TestPermohonanStoreInsertRequestRetriesATakenReference(t *testing.T) {
	f := &fakeInserter{taken: 2}
	got, err := insertRequest(context.Background(), f, store.InsertRequestParams{}, counterReference())
	if err != nil {
		t.Fatal(err)
	}
	// Three distinct references, one per call: a retry that reused the taken reference would end in 01, 01, 03.
	if want := []string{"PMH-00000001", "PMH-00000002", "PMH-00000003"}; !slices.Equal(f.refs, want) || got.Reference != "PMH-00000003" {
		t.Fatalf("calls %v, reference %q, want %v with the third kept", f.refs, got.Reference, want)
	}
}

func TestPermohonanStoreInsertRequestGivesUpAfterTheAttempts(t *testing.T) {
	f := &fakeInserter{taken: 1000}
	_, err := insertRequest(context.Background(), f, store.InsertRequestParams{}, counterReference())
	if !errors.Is(err, errReferenceExhausted) {
		t.Fatalf("error %v, want errReferenceExhausted", err)
	}
	if len(f.refs) != maxReferenceAttempts {
		t.Fatalf("%d calls, want %d", len(f.refs), maxReferenceAttempts)
	}
}

func TestPermohonanStoreInsertRequestReturnsOtherErrorsAtOnce(t *testing.T) {
	boom := &pgconn.PgError{Code: pgUniqueViolation, ConstraintName: constraintCreateKey}
	f := &fakeInserter{err: boom}
	_, err := insertRequest(context.Background(), f, store.InsertRequestParams{}, counterReference())
	if !errors.Is(err, boom) || len(f.refs) != 1 {
		t.Fatalf("error %v after %d calls, want the unique violation after 1 call", err, len(f.refs))
	}
}

func TestPermohonanStoreDaySlot(t *testing.T) {
	cases := []struct {
		part       store.PermohonanDayPart
		lower, top int32
	}{
		{store.PermohonanDayPartFULL, 0, 2},
		{store.PermohonanDayPartMORNING, 0, 1},
		{store.PermohonanDayPartAFTERNOON, 1, 2},
	}
	for _, c := range cases {
		slot, err := daySlot(c.part)
		if err != nil {
			t.Fatalf("%s: %v", c.part, err)
		}
		if slot.Lower.Int32 != c.lower || slot.Upper.Int32 != c.top ||
			slot.LowerType != pgtype.Inclusive || slot.UpperType != pgtype.Exclusive || !slot.Valid {
			t.Fatalf("%s: slot %+v, want [%d,%d)", c.part, slot, c.lower, c.top)
		}
	}
	if _, err := daySlot("NOON"); err == nil {
		t.Fatal("an unknown day part must fail")
	}
}

func TestPermohonanStoreConstraintClassification(t *testing.T) {
	wrap := func(code, name string) error {
		return fmt.Errorf("insert: %w", &pgconn.PgError{Code: code, ConstraintName: name})
	}
	if !isUniqueViolation(wrap(pgUniqueViolation, constraintCreateKey), constraintCreateKey) {
		t.Fatal("a wrapped unique violation of the create key must match")
	}
	if isUniqueViolation(wrap(pgUniqueViolation, constraintReference), constraintCreateKey) {
		t.Fatal("another constraint must not match")
	}
	if isUniqueViolation(wrap(pgForeignKeyViolation, constraintCreateKey), constraintCreateKey) {
		t.Fatal("another SQLSTATE must not match")
	}
	if !isDayOverlap(wrap(pgExclusionViolation, constraintDayOverlap)) {
		t.Fatal("the exclusion violation of the day claims must be an overlap")
	}
	if isDayOverlap(errors.New("plain")) || isUniqueViolation(nil, constraintCreateKey) {
		t.Fatal("a plain error and nil must not match")
	}
}
