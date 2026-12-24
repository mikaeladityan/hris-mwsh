package rbac_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const posHeader = "name,is_cross_division\r\n"

func rankOf(t *testing.T, f importFixture, name string) string {
	t.Helper()
	return queryString(t, f.pool, `SELECT COALESCE(rank::text, 'none') || '/' || is_cross_division::text FROM positions WHERE name = $1`, name)
}

// AC15 (BR10, BR11): `manajer` exists, so it is skipped; `Staf` is created with the next rank; a flag that is not
// ya, tidak, true, or false is a row error.
func TestPositionImportSkipsAnExistingNameAndRanksTheNewOnesInFileOrder(t *testing.T) { // AC15
	f := newImportFixture(t)
	rank := 3
	f.position("Manajer", "manajer", &rank, false)
	roles := queryInt(t, f.pool, `SELECT count(*)::int FROM roles`)

	pv := f.mustPreview("positions", posHeader+"manajer,\r\nStaf,ya\r\nSupervisor,\r\nAhli,mungkin\r\n")

	if it := issueOf(pv, 2, "name"); it == nil || it.Code != "KEY_EXISTS" || it.Severity != "WARNING" {
		t.Fatalf("row 2 issue = %+v, want a KEY_EXISTS warning", it)
	}
	if it := issueOf(pv, 5, "is_cross_division"); it == nil || it.Code != "INVALID_BOOLEAN" {
		t.Fatalf("row 5 issue = %+v, want INVALID_BOOLEAN", it)
	}
	if pv.ValidRows != 3 || pv.ErrorRows != 1 || pv.Actions.Create != 2 || pv.Actions.Skip != 1 {
		t.Fatalf("preview = %+v", pv)
	}

	_, st := f.finish("positions", posHeader+"manajer,\r\nStaf,ya\r\nSupervisor,\r\nAhli,mungkin\r\n")

	wantCounts(t, st, 2, 1, 0, 1)
	for name, want := range map[string]string{"Manajer": "3/false", "Staf": "4/true", "Supervisor": "5/false"} {
		if got := rankOf(t, f, name); got != want {
			t.Errorf("position %s = %q, want %q", name, got, want)
		}
	}
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM roles`); n != roles {
		t.Fatalf("roles = %d, want %d: a new position has no Jabatan (BR12)", n, roles)
	}
}

// D09, L145 (review finding s8-F2): a chunk writes its new positions with one statement. The ranks keep the file order,
// and two names with the same slug get the next free slug inside the chunk.
func TestPositionImportChunkKeepsRankOrderAndSlugsForManyNewPositions(t *testing.T) {
	f := newImportFixture(t)
	// One chunk of 500 new positions (importChunkSize). A statement trigger logs each INSERT statement on positions, so
	// the test fails when the writer inserts the rows one by one (finding mdi-r1-r1-s1-F2).
	t.Cleanup(func() {
		mustExec(t, f.pool, `DROP TRIGGER IF EXISTS position_insert_log_trg ON positions`)
		mustExec(t, f.pool, `DROP FUNCTION IF EXISTS position_insert_log_fn()`)
		mustExec(t, f.pool, `DROP TABLE IF EXISTS position_insert_log`)
	})
	mustExec(t, f.pool, `CREATE TABLE position_insert_log (id serial PRIMARY KEY, n int NOT NULL)`)
	mustExec(t, f.pool, `CREATE FUNCTION position_insert_log_fn() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN INSERT INTO position_insert_log (n) SELECT count(*) FROM new_rows; RETURN NULL; END $$`)
	mustExec(t, f.pool, `CREATE TRIGGER position_insert_log_trg AFTER INSERT ON positions
		REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION position_insert_log_fn()`)
	csv := posHeader + "Dup Name,\r\nDup-Name,\r\n"
	for i := 0; i < 498; i++ {
		csv += fmt.Sprintf("Posisi %03d,\r\n", i)
	}

	_, st := f.finish("positions", csv)

	wantCounts(t, st, 500, 0, 0, 0)
	if got := queryInt(t, f.pool, `SELECT count(*)::int FROM position_insert_log`); got != 1 {
		t.Fatalf("INSERT statements on positions = %d, want 1", got)
	}
	if got := queryInt(t, f.pool, `SELECT n FROM position_insert_log`); got != 500 {
		t.Fatalf("rows in the one INSERT = %d, want 500", got)
	}
	first := queryInt(t, f.pool, `SELECT rank FROM positions WHERE name = 'Dup Name'`)
	if got := queryInt(t, f.pool, `SELECT rank FROM positions WHERE name = 'Posisi 497'`); got != first+499 {
		t.Fatalf("rank of the last row = %d, want %d", got, first+499)
	}
	if got := queryString(t, f.pool, `SELECT slug FROM positions WHERE name IN ('Dup Name', 'Dup-Name') ORDER BY rank`); got != "dup-name" {
		t.Fatalf("first slug = %q, want dup-name", got)
	}
	if got := queryString(t, f.pool, `SELECT slug FROM positions WHERE name = 'Dup-Name'`); got != "dup-name-2" {
		t.Fatalf("second slug = %q, want dup-name-2", got)
	}
}

// Settings BR55 (review finding s7-F4): the end line of a position import holds the five counts.
func TestPositionImportEndLineHasTheFiveCounts(t *testing.T) {
	f := newImportFixture(t)

	f.finish("positions", posHeader+"Staf,ya\r\n")

	got := queryString(t, f.pool, `SELECT description FROM logging_activities WHERE description LIKE '%selesai%'`)
	if want := "Impor positions selesai: dibuat 1, diperbarui 0, dilewati 0, gagal 0, ditolak 0"; !strings.HasSuffix(got, want) {
		t.Fatalf("end line = %q, want it to end with %q", got, want)
	}
}

// A name that exists as a system position counts too; a duplicate in the file and a formula cell are errors; the
// flag accepts true, false, ya, tidak in any case.
func TestPositionImportChecksTheNameAndTheFlag(t *testing.T) {
	f := newImportFixture(t)

	pv := f.mustPreview("positions", posHeader+"super admin,\r\nBaru,TRUE\r\nbaru,Tidak\r\n=x,\r\nLain,False\r\n")

	if it := issueOf(pv, 2, "name"); it == nil || it.Code != "KEY_EXISTS" {
		t.Fatalf("a system position name = %+v, want KEY_EXISTS", it)
	}
	if it := issueOf(pv, 4, "name"); it == nil || it.Code != "DUPLICATE_KEY" {
		t.Fatalf("row 4 = %+v, want DUPLICATE_KEY", it)
	}
	if it := issueOf(pv, 5, "name"); it == nil || it.Code != "FORMULA_CHARACTER" {
		t.Fatalf("row 5 = %+v, want FORMULA_CHARACTER", it)
	}
	if pv.ValidRows != 3 {
		t.Fatalf("valid = %d, want 3 (the system name, Baru, Lain)", pv.ValidRows)
	}
}

// BR10 (flow rule 5): a chunk takes the position order lock of the manual create and waits while a writer holds it.
func TestPositionImportChunkWaitsForThePositionOrderLock(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("positions", posHeader+"Staf,\r\n")
	if _, err := f.svc.ExecuteImport(f.ctx, "positions", pv.ImportId); err != nil {
		t.Fatal(err)
	}
	release := f.holdLock(7_301_002)
	done := make(chan error, 1)

	go func() { done <- f.runJob(pv.ImportId, "positions", 1, 3) }()

	select {
	case err := <-done:
		t.Fatalf("the job finished while the order lock was held: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := rankOf(t, f, "Staf"); got != "1/false" {
		t.Fatalf("Staf = %q, want rank 1", got)
	}
}
