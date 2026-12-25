package rbac_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Tests of the name tidy-up on the position paths (employee README BR70, BR74, BR77, BR79; AC162 to AC164, AC166,
// AC181, AC182). The first value of `name_tidy.rules` is in force unless a test sets another: fixed words bin,
// binti, van, de, al and the short-capitals limit 3.

const (
	nameTidyKey        = "name_tidy.rules"
	nameTidyFirstValue = `{"fixed_words":["bin","binti","van","de","al"],"short_capitals_max_letters":3}`
	nameTidyLimit4     = `{"fixed_words":["bin","binti","van","de","al"],"short_capitals_max_letters":4}`
	// The limit 99 breaks the catalog schema (maximum 10).
	nameTidyInvalidValue = `{"fixed_words":["bin"],"short_capitals_max_letters":99}`
)

// setNameTidyRules makes value the only global version of the parameter; an empty value leaves no version, so the
// loader has no value (BR79). The versions are a singleton of the package database: the cleanup puts the first value
// back (L279, L361).
func setNameTidyRules(t testing.TB, pool *pgxpool.Pool, value string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ($1, 'settings', 'Aturan perapian nama', 'object', '{"type":"object"}'::jsonb,
		        ARRAY['global']::settings_scope_level[], now()) ON CONFLICT (key) DO NOTHING`, nameTidyKey)
	reset := func(v string) {
		mustExec(t, pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, nameTidyKey)
		if v != "" {
			mustExec(t, pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
				VALUES ($1, 'global', $2::jsonb, '2020-01-01', now())`, nameTidyKey, v)
		}
	}
	reset(value)
	t.Cleanup(func() { reset(nameTidyFirstValue) })
}

func positionCount(t testing.TB, pool *pgxpool.Pool) int {
	t.Helper()
	return queryInt(t, pool, `SELECT count(*)::int FROM positions`)
}

func TestAC162_CreateTidiesThePositionNameBeforeTheCheckAndTheSlug(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)

	rec := e.do("POST", posBase, manager, map[string]any{"name": "  kepala   UNIT "})

	wantStatus(t, rec, 201)
	if got := data(t, rec); str(got, "name") != "Kepala Unit" || str(got, "slug") != "kepala-unit" {
		t.Fatalf("created = %v, want Kepala Unit and kepala-unit", got)
	}
	if got := e.lastActivity(); got.Description != `Posisi "Kepala Unit" dibuat (rank 1)` {
		t.Fatalf("activity = %+v", got)
	}
	// The same typed text now meets the stored tidy name.
	wantError(t, e.do("POST", posBase, manager, map[string]any{"name": "kepala unit"}), 409, "ConflictError", "CONFLICT")
}

func TestAC163_RenameTidiesTheNameAndKeepsTheSlug(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	rank := 1
	id := e.position("Staff", "staff", &rank, false)

	rec := e.do("PATCH", posBase+"/"+id, manager, map[string]any{"name": "STAFF  senior"})

	wantStatus(t, rec, 200)
	if got := data(t, rec); str(got, "name") != "Staff Senior" || str(got, "slug") != "staff" {
		t.Fatalf("updated = %v, want Staff Senior with the slug staff", got)
	}
	if got := queryString(t, e.pool, `SELECT name || '|' || slug FROM positions WHERE id = $1`, id); got != "Staff Senior|staff" {
		t.Fatalf("stored = %q", got)
	}
}

func TestAC182_AStoredNameWithTwoSpacesBlocksTheTidyNameOnCreateAndRename(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	one, two := 1, 2
	stored := e.position("Staff  A", "staff-a", &one, false)
	other := e.position("Lain", "lain", &two, false)
	before := positionCount(t, e.pool)

	wantError(t, e.do("POST", posBase, manager, map[string]any{"name": "Staff A"}), 409, "ConflictError", "CONFLICT")
	wantError(t, e.do("PATCH", posBase+"/"+other, manager, map[string]any{"name": "staff a"}), 409, "ConflictError", "CONFLICT")

	if n := positionCount(t, e.pool); n != before {
		t.Fatalf("positions = %d, want %d: a refused create adds no row", n, before)
	}
	if got := queryString(t, e.pool, `SELECT name FROM positions WHERE id = $1`, other); got != "Lain" {
		t.Fatalf("name = %q, want Lain: a refused rename changes nothing", got)
	}
	// The same position renamed to its own tidy name succeeds.
	rec := e.do("PATCH", posBase+"/"+stored, manager, map[string]any{"name": "Staff A"})
	wantStatus(t, rec, 200)
	if got := str(data(t, rec), "name"); got != "Staff A" {
		t.Fatalf("name = %q, want Staff A", got)
	}
}

// BR74: the key check reads the stored names after it holds POSITION_ORDER, so a name that commits while the request
// waits for the lock still blocks it (L381, L475).
func TestAC182_TheKeyCheckRunsInsideThePositionOrderLock(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemPositionManage)
	release := e.holdTx(func(exec func(sql string, args ...any)) {
		exec(`SELECT pg_advisory_xact_lock($1::bigint)`, lockPositionOrder)
		exec(`INSERT INTO positions (id, name, slug, rank, is_system, updated_at)
			VALUES (gen_random_uuid()::text, 'Staff  A', 'staff-a', 1, false, now() AT TIME ZONE 'UTC')`)
	})

	pending := e.sendAsync("POST", posBase, manager, map[string]any{"name": "Staff A"})
	wantPending(t, pending)
	release()

	wantError(t, await(t, pending), 409, "ConflictError", "CONFLICT")
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM positions WHERE name = 'Staff A'`); n != 0 {
		t.Fatalf("positions named Staff A = %d, want 0", n)
	}
}

// BR79: a missing rules value and an invalid one both end a write with a name in a 500 (ntp1-s0-F8, ntbe-r1-s7-F1).
var nameTidyBadRules = []struct{ name, value string }{
	{"no value", ""},
	{"invalid value", nameTidyInvalidValue},
}

func TestBR79_APositionWriteAnswers500WhenTheRulesAreMissingOrInvalid(t *testing.T) {
	for _, tc := range nameTidyBadRules {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			manager := e.staffAll(rbac.SystemPositionManage)
			rank := 1
			id := e.position("Staff", "staff", &rank, false)
			setNameTidyRules(t, e.pool, tc.value)
			before := positionCount(t, e.pool)

			rec := e.do("POST", posBase, manager, map[string]any{"name": "RAHASIA baru"})
			wantStatus(t, rec, 500)
			if strings.Contains(rec.Body.String(), "RAHASIA") || strings.Contains(rec.Body.String(), "name_tidy") {
				t.Fatalf("the 500 body leaks text: %s", rec.Body.String())
			}
			wantStatus(t, e.do("PATCH", posBase+"/"+id, manager, map[string]any{"name": "Ganti"}), 500)

			if n := positionCount(t, e.pool); n != before {
				t.Fatalf("positions = %d, want %d: the failed create adds no row", n, before)
			}
			if got := queryString(t, e.pool, `SELECT name || '|' || slug FROM positions WHERE id = $1`, id); got != "Staff|staff" {
				t.Fatalf("stored = %q, want Staff|staff: the failed rename keeps the name and the slug", got)
			}
			// A write that sends no name reads no rules (BR75).
			wantStatus(t, e.do("PATCH", posBase+"/"+id, manager, map[string]any{"is_cross_division": true}), 200)
		})
	}
}

// BR74: the rules version is the one in force on the business date. At 17:30 UTC on 31 January it is already 1 February
// in Jakarta, so the version that starts on 1 February (limit 4) applies. A process-zone date would pick the version of
// 31 January (limit 3) and write "Budi Bpjs" (ntbe-r2-s4-F1).
func TestBR74_ThePositionPathReadsTheRulesVersionOfTheBusinessDate(t *testing.T) {
	now := func() time.Time { return time.Date(2027, time.January, 31, 17, 30, 0, 0, time.UTC) }
	e := newEnvAt(t, now, "Asia/Jakarta")
	manager := e.staffAll(rbac.SystemPositionManage)
	mustExec(t, e.pool, `UPDATE settings_parameter_versions SET effective_to = '2027-02-01' WHERE parameter_key = $1`, nameTidyKey)
	mustExec(t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', $2::jsonb, '2027-02-01', now())`, nameTidyKey, nameTidyLimit4)

	rec := e.do("POST", posBase, manager, map[string]any{"name": "Budi BPJS"})

	wantStatus(t, rec, 201)
	if got := str(data(t, rec), "name"); got != "Budi BPJS" {
		t.Fatalf("name = %q, want Budi BPJS (the version of 1 February, limit 4)", got)
	}
}

// AC166: only a person name and a position name are tidied. A Division name stays as typed.
func TestAC166_ADivisionNameIsStoredAsTyped(t *testing.T) {
	e := newEnv(t)
	manager := e.staffAll(rbac.SystemDivisionManage)

	rec := e.do("POST", divBase, manager, map[string]any{"name": "it support"})

	wantStatus(t, rec, 201)
	if got := str(data(t, rec), "name"); got != "it support" {
		t.Fatalf("name = %q, want it support", got)
	}
	if got := queryString(t, e.pool, `SELECT name FROM divisions WHERE slug = 'it-support'`); got != "it support" {
		t.Fatalf("stored = %q, want it support", got)
	}
}

func TestAC164_ThePreviewKeysOnTheTidyResultAndTheCacheKeepsTheTypedName(t *testing.T) {
	f := newImportFixture(t)
	rank := 1
	f.position("Kepala Unit", "kepala-unit", &rank, false)

	// Two spaces between the words: a bare lower-case compare of the typed text would not match the stored name.
	pv := f.mustPreview("positions", posHeader+"kepala  UNIT,\r\nBaru  SEKALI,\r\n")

	if it := issueOf(pv, 2, "name"); it == nil || it.Code != "KEY_EXISTS" {
		t.Fatalf("row 2 = %+v, want KEY_EXISTS on the match key of the tidy result", it)
	}
	if len(pv.SampleRows) != 2 || pv.SampleRows[1].Cells["name"] != "Baru  SEKALI" {
		t.Fatalf("sample rows = %+v, want the typed name in the cache", pv.SampleRows)
	}
}

func TestAC164_TheJobStoresTheTidyName(t *testing.T) {
	f := newImportFixture(t)

	_, st := f.finish("positions", posHeader+"kepala UNIT,\r\n")

	wantCounts(t, st, 1, 0, 0, 0)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM positions WHERE name = 'Kepala Unit' AND slug = 'kepala-unit'`); n != 1 {
		t.Fatalf("Kepala Unit rows = %d, want 1", n)
	}
}

// Both rows have the match key of `i.x`, but their tidy results differ: a word with a dot stays as typed (BR72 step
// 3(b)), so `ı.x` and `I.x` stay apart and only the match key joins them (ntci-r1 F1). A plain string compare of the
// tidy results finds no duplicate, so the test fails without the match key. The name check of the import
// (`letterOrDigit`) accepts ASCII letters and digits only, so the dotless letter comes with an ASCII letter: the row
// `ı` alone would answer NAME_NO_LETTER_OR_DIGIT before the duplicate check.
func TestAC164_TwoRowsWithOneMatchKeyAreDuplicates(t *testing.T) {
	f := newImportFixture(t)

	pv := f.mustPreview("positions", posHeader+"ı.x,\r\nI.x,\r\n")

	if it := issueOf(pv, 3, "name"); it == nil || it.Code != "DUPLICATE_KEY" {
		t.Fatalf("row 3 = %+v, want DUPLICATE_KEY", it)
	}
}

func TestAC181_TheJobTidiesWithTheRulesThatItReadsAtItsStart(t *testing.T) {
	for _, tc := range []struct{ name, rules, want string }{
		{"limit raised to 4", nameTidyLimit4, "Budi BPJS"},
		{"limit stays 3", nameTidyFirstValue, "Budi Bpjs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newImportFixture(t)
			pv := f.mustPreview("positions", posHeader+"Budi BPJS,\r\n")
			if _, err := f.svc.ExecuteImport(f.ctx, "positions", pv.ImportId); err != nil {
				t.Fatal(err)
			}
			setNameTidyRules(t, f.pool, tc.rules)

			if err := f.runJob(pv.ImportId, "positions", 1, 3); err != nil {
				t.Fatal(err)
			}

			if n := queryInt(t, f.pool, `SELECT count(*)::int FROM positions WHERE name = $1`, tc.want); n != 1 {
				t.Fatalf("positions named %q = %d, want 1", tc.want, n)
			}
		})
	}
}

func TestAC182_TheJobSkipsANameThatTheKeyCheckFindsAndGoesOn(t *testing.T) {
	f := newImportFixture(t)
	pv := f.mustPreview("positions", posHeader+"Staff A,\r\nLanjut,\r\n")
	if _, err := f.svc.ExecuteImport(f.ctx, "positions", pv.ImportId); err != nil {
		t.Fatal(err)
	}
	rank := 1
	f.position("Staff  A", "staff-a", &rank, false) // stored after the preview, with two spaces

	if err := f.runJob(pv.ImportId, "positions", 1, 3); err != nil {
		t.Fatal(err)
	}

	st, err := f.svc.ImportStatus(f.ctx, "positions", pv.ImportId)
	if err != nil {
		t.Fatal(err)
	}
	wantCounts(t, st, 1, 1, 0, 0)
	if n := queryInt(t, f.pool, `SELECT count(*)::int FROM positions WHERE name = 'Staff A'`); n != 0 {
		t.Fatalf("positions named Staff A = %d, want 0", n)
	}
}

func TestBR79_ThePositionImportPreviewFailsAndStoresNoRunWhenTheRulesAreMissingOrInvalid(t *testing.T) {
	for _, tc := range nameTidyBadRules {
		t.Run(tc.name, func(t *testing.T) {
			f := newImportFixture(t)
			setNameTidyRules(t, f.pool, tc.value)

			if _, err := f.preview("positions", posHeader+"Staf,\r\n"); err == nil {
				t.Fatal("the preview succeeded without a usable rules value")
			}

			if n := queryInt(t, f.pool, `SELECT count(*)::int FROM import_runs`); n != 0 {
				t.Fatalf("import runs = %d, want 0", n)
			}
			// The division import reads no rules (BR70).
			if _, err := f.preview("divisions", divHeader+"Operasi,\r\n"); err != nil {
				t.Fatalf("division preview: %v", err)
			}
		})
	}
}

func TestBR79_ThePositionImportJobWritesNothingWhenTheRulesAreMissingOrInvalid(t *testing.T) {
	for _, tc := range nameTidyBadRules {
		t.Run(tc.name, func(t *testing.T) {
			f := newImportFixture(t)
			pv := f.mustPreview("positions", posHeader+"Staf,\r\n")
			if _, err := f.svc.ExecuteImport(f.ctx, "positions", pv.ImportId); err != nil {
				t.Fatal(err)
			}
			setNameTidyRules(t, f.pool, tc.value)
			before := positionCount(t, f.pool)

			_ = f.runJob(pv.ImportId, "positions", 3, 3) // the last attempt: the run ends failed

			if n := positionCount(t, f.pool); n != before {
				t.Fatalf("positions = %d, want %d", n, before)
			}
			st, err := f.svc.ImportStatus(f.ctx, "positions", pv.ImportId)
			if err != nil {
				t.Fatal(err)
			}
			if st.State != "failed" {
				t.Fatalf("state = %q, want failed after the last attempt", st.State)
			}
		})
	}
}
