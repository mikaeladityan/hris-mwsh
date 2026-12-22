package settings_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/migrations"
)

const (
	hrCoreSeedFile = "00009_hr_core_seed.sql"
	seededKinds    = `('assignment_type','work_arrangement','status_change_reason')`
)

// seedUpSQL returns the Up block of the HR core seed migration, so the test runs the shipped statements.
func seedUpSQL(t *testing.T) string {
	t.Helper()
	raw, err := migrations.FS.ReadFile(hrCoreSeedFile)
	if err != nil {
		t.Fatalf("read %s: %v", hrCoreSeedFile, err)
	}
	up, _, found := strings.Cut(string(raw), "-- +goose Down")
	if !found {
		t.Fatalf("%s has no Down block", hrCoreSeedFile)
	}
	up = strings.ReplaceAll(up, "-- +goose Up", "")
	up = strings.ReplaceAll(up, "-- +goose StatementBegin", "")
	up = strings.ReplaceAll(up, "-- +goose StatementEnd", "")
	return up
}

func countRows(t *testing.T, e *env, sql string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

func seedCounts(t *testing.T, e *env) (kinds, items int) {
	t.Helper()
	kinds = countRows(t, e, `SELECT count(*) FROM reference_list_kinds WHERE kind IN `+seededKinds)
	items = countRows(t, e, `SELECT count(*) FROM reference_list_items WHERE kind IN `+seededKinds)
	return kinds, items
}

// clearSeed removes the seeded rows, so a test starts from a database where the seed has not run.
func clearSeed(t *testing.T, e *env) {
	t.Helper()
	mustExec(t, e.pool, `DELETE FROM reference_list_items WHERE kind IN `+seededKinds)
	mustExec(t, e.pool, `DELETE FROM reference_list_kinds WHERE kind IN `+seededKinds)
}

func lookupKind(t *testing.T, e *env, kind string) contract.ResponseSettingsLookupList {
	t.Helper()
	var got contract.ResponseSettingsLookupList
	strictData(t, e.do("GET", base+"/lookups/reference-lists/"+kind, e.staff().Token, nil), &got)
	return got
}

// O-AC21: the work_arrangement list holds exactly "Full WFO" and "Hybrid", and the other two kinds exist.
func TestO_AC21_SeedGivesTheWorkArrangementListFullWFOAndHybrid(t *testing.T) {
	e := newEnv(t)
	clearSeed(t, e)

	// Without the seed the kind is unknown: this is the failing state the seed fixes.
	wantError(t, e.do("GET", base+"/lookups/reference-lists/work_arrangement", e.staff().Token, nil), 404, "")

	mustExec(t, e.pool, seedUpSQL(t))

	got := lookupKind(t, e, "work_arrangement")
	wantCodes(t, got, "FULL_WFO", "HYBRID")
	if got.Items[0].Name != "Full WFO" || got.Items[1].Name != "Hybrid" {
		t.Fatalf("names = %q, %q; want Full WFO, Hybrid", got.Items[0].Name, got.Items[1].Name)
	}
	wantCodes(t, lookupKind(t, e, "assignment_type"), "PRIMARY", "TEMPORARY", "BUSINESS_TRAVEL")
	wantCodes(t, lookupKind(t, e, "status_change_reason"), "START_DATE")
}

// The seed is idempotent: the first run inserts 3 kinds and 6 items, a re-run inserts nothing and keeps an HR edit.
func TestSeedHRCoreIsIdempotentAndKeepsAnEdit(t *testing.T) {
	e := newEnv(t)
	clearSeed(t, e)
	up := seedUpSQL(t)

	mustExec(t, e.pool, up)
	kinds, items := seedCounts(t, e)
	if kinds != 3 || items != 6 {
		t.Fatalf("first run: %d kinds, %d items; want 3 and 6 (positive control)", kinds, items)
	}

	mustExec(t, e.pool, `UPDATE reference_list_items SET name = 'Renamed by HR', active = false
		WHERE kind = 'work_arrangement' AND code = 'HYBRID'`)
	mustExec(t, e.pool, up)

	kinds, items = seedCounts(t, e)
	if kinds != 3 || items != 6 {
		t.Fatalf("second run: %d kinds, %d items; want 3 and 6 (nothing inserted)", kinds, items)
	}
	if n := countRows(t, e, `SELECT count(*) FROM reference_list_items
		WHERE kind = 'work_arrangement' AND code = 'HYBRID' AND name = 'Renamed by HR' AND NOT active`); n != 1 {
		t.Fatalf("a re-run overwrote the HR edit (matching rows = %d)", n)
	}
}
