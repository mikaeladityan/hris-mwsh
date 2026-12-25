package seed_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/app"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
)

// The seed keys: the sensitive time off keys and the two keys with a value per leave type.
const timeOffKeys = `'leave.annual.days', 'leave.annual.eligible', 'leave.annual.period_months', 'leave.annual.expiry_months',
	'leave.annual.carry_over_max_days', 'leave.comp.expiry_days', 'leave.type.max_days_per_request',
	'permohonan.backdate.max_work_days', 'permohonan.attachment.from_day', 'overtime.eligible',
	'overtime.max_minutes_per_day', 'overtime.max_minutes_per_week', 'overtime.holiday_work.full_day_min_percent',
	'overtime.holiday_work.half_day_min_percent'`

var seedDay = time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)

// freshTimeOffSeed puts the database in the state before the first seed: the catalog is synced, and no row of the seed exists.
// The rows are removed in the order of their foreign keys: versions, then the items (the attributes follow their item).
func freshTimeOffSeed(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	reg, err := app.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncCatalog(ctx(t), pool, reg, seedDay); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`DELETE FROM settings_parameter_versions WHERE parameter_key IN (` + timeOffKeys + `)`,
		`DELETE FROM reference_list_items WHERE kind = 'leave_type'`,
		`DELETE FROM reference_list_kinds WHERE kind = 'leave_type'`,
		`DELETE FROM leave_cursors`,
	} {
		if _, err := pool.Exec(ctx(t), sql); err != nil {
			t.Fatalf("reset %q: %v", sql, err)
		}
	}
	return pool
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx(t), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", sql, err)
	}
	return n
}

// seedCounts reads every table that the seed writes.
func seedCounts(t *testing.T, pool *pgxpool.Pool) [5]int {
	t.Helper()
	return [5]int{
		count(t, pool, `SELECT count(*) FROM reference_list_kinds WHERE kind = 'leave_type'`),
		count(t, pool, `SELECT count(*) FROM reference_list_items WHERE kind = 'leave_type'`),
		count(t, pool, `SELECT count(*) FROM leave_types`),
		count(t, pool, `SELECT count(*) FROM settings_parameter_versions WHERE parameter_key IN (`+timeOffKeys+`)`),
		count(t, pool, `SELECT count(*) FROM leave_cursors`),
	}
}

func TestPostSyncSeedEmptyDatabase(t *testing.T) {
	pool := freshTimeOffSeed(t)

	first, err := seed.PostSync(ctx(t), pool, seedDay)
	if err != nil {
		t.Fatal(err)
	}
	want := seed.PostSyncResult{LeaveTypes: 10, LeaveTypeAttributes: 10, GlobalVersions: 14, LeaveTypeVersions: 8, Cursors: 1}
	if first != want {
		t.Fatalf("first run = %+v; want %+v", first, want)
	}
	afterFirst := seedCounts(t, pool)
	if afterFirst != [5]int{1, 10, 10, 22, 1} {
		t.Fatalf("row counts after the first run = %v; want [1 10 10 22 1]", afterFirst)
	}

	second, err := seed.PostSync(ctx(t), pool, seedDay.AddDate(0, 0, 3))
	if err != nil {
		t.Fatal(err)
	}
	if second.Changed() {
		t.Fatalf("second run wrote %+v; want nothing", second)
	}
	if got := seedCounts(t, pool); got != afterFirst {
		t.Fatalf("row counts after the second run = %v; want %v", got, afterFirst)
	}
}

// Found by TestSeedAtasanThenHRStepForTwoProcesses (plan T69): the first annual adjustment of an employee reads the
// period length on the join date, which is before the go-live date. The first value of leave.annual.period_months holds
// from a date before every join date, so that read finds a value. The other keys are read on the business date only.
func TestPostSyncSeedPeriodMonthsHoldsOnAPastJoinDate(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}

	// Read through the Settings resolver, so an ended or cancelled version cannot pass (towire-r1-s15-F1). 1999-12-31 is the
	// day before the year 2000 and 1900-01-01 is the first day that the seed covers (towire-r1-s14-F1, BR3).
	reader := platformsettings.NewReader()
	for _, on := range []time.Time{
		time.Date(1900, time.January, 1, 0, 0, 0, 0, time.UTC),
		time.Date(1999, time.December, 31, 0, 0, 0, 0, time.UTC),
		time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC),
	} {
		got, err := reader.Resolve(ctx(t), pool, platformsettings.NewKey("leave.annual.period_months"), platformsettings.Subject{}, on)
		if err != nil {
			t.Fatalf("leave.annual.period_months on %s: %v", on.Format(time.DateOnly), err)
		}
		if string(got.Value) != "12" {
			t.Fatalf("leave.annual.period_months on %s = %s, want 12", on.Format(time.DateOnly), got.Value)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM settings_parameter_versions
		WHERE parameter_key = 'leave.annual.days' AND scope_key = 'global' AND effective_from = $1::date`, seedDay); n != 1 {
		t.Fatalf("leave.annual.days must start on the go-live date; found %d", n)
	}
}

func TestPostSyncSeedFailsBeforeTheCatalogSync(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := pool.Exec(ctx(t), `DELETE FROM settings_parameters WHERE key = 'leave.annual.days'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		reg, err := app.NewCatalog()
		if err == nil {
			_, err = app.SyncCatalog(ctx(t), pool, reg, seedDay)
		}
		if err != nil {
			t.Error(err)
		}
	})
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err == nil {
		t.Fatal("PostSync succeeded without the catalog row of leave.annual.days; want a foreign key error")
	}
	if got := seedCounts(t, pool); got != [5]int{0, 0, 0, 0, 0} {
		t.Fatalf("a failed run left rows: %v", got)
	}
}

func TestPostSyncSeedLeaveCursor(t *testing.T) {
	base := freshTimeOffSeed(t)
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-12-27 00:30 in Jakarta is 2026-12-26 17:30 UTC: a session in UTC would give the 26th. Every connection of this
	// pool runs in UTC, so any connection that PostSync takes has the zone (towire-r1-s15-F2).
	cfg := base.Config().Copy()
	cfg.ConnConfig.RuntimeParams["TimeZone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(ctx(t), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := seed.PostSync(ctx(t), pool, time.Date(2026, 12, 27, 0, 30, 0, 0, jakarta)); err != nil {
		t.Fatal(err)
	}
	read := func() (string, int) {
		var d string
		if err := pool.QueryRow(ctx(t), `SELECT grant_from::text FROM leave_cursors WHERE name = 'annual_grant'`).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d, count(t, pool, `SELECT count(*) FROM leave_cursors`)
	}
	if d, n := read(); d != "2026-12-27" || n != 1 {
		t.Fatalf("cursor = %s, %d rows; want 2026-12-27, 1 row", d, n)
	}

	if _, err := seed.PostSync(ctx(t), pool, time.Date(2027, 1, 9, 10, 0, 0, 0, jakarta)); err != nil {
		t.Fatal(err)
	}
	if d, n := read(); d != "2026-12-27" || n != 1 {
		t.Fatalf("cursor after a later run = %s, %d rows; want the first date 2026-12-27, 1 row", d, n)
	}
}

func TestPostSyncSeedLeaveTypes_AC14(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}

	if n := count(t, pool, `SELECT count(*) FROM reference_list_kinds WHERE kind = 'leave_type' AND managed_by_module`); n != 1 {
		t.Fatalf("kind row leave_type with managed_by_module = %d rows; want 1", n)
	}
	type attrs struct {
		deducts, rule, basis string
		paid, excuses, half  bool
	}
	cases := map[string]attrs{
		"Tugas luar": {"NONE", "NEVER", "WORK_DAYS", true, false, false},
		"Sakit":      {"NONE", "FROM_NTH_DAY", "WORK_DAYS", true, true, false},
		"Tahunan":    {"ANNUAL", "NEVER", "WORK_DAYS", true, true, true},
		"Melahirkan": {"NONE", "ALWAYS", "CALENDAR_DAYS", true, true, false},
	}
	for name, want := range cases {
		var got attrs
		err := pool.QueryRow(ctx(t), `SELECT lt.deducts, lt.document_rule, lt.count_basis, lt.paid, lt.excuses_attendance, lt.allows_half_day
			FROM reference_list_items i JOIN leave_types lt ON lt.item_id = i.id WHERE i.kind = 'leave_type' AND i.name = $1`, name).
			Scan(&got.deducts, &got.rule, &got.basis, &got.paid, &got.excuses, &got.half)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s = %+v; want %+v", name, got, want)
		}
	}
	rows, err := pool.Query(ctx(t), `SELECT i.name FROM leave_types lt JOIN reference_list_items i ON i.id = lt.item_id
		WHERE lt.eligible_gender = 'FEMALE' ORDER BY i.name`)
	if err != nil {
		t.Fatal(err)
	}
	var forWomen []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		forWomen = append(forWomen, name)
	}
	rows.Close()
	if !slices.Equal(forWomen, []string{"Haid", "Melahirkan"}) {
		t.Errorf("types for women = %v; want [Haid Melahirkan]", forWomen)
	}

	value := func(key, typeName string) string {
		var v string
		var err error
		if typeName == "" {
			err = pool.QueryRow(ctx(t), `SELECT value::text FROM settings_parameter_versions WHERE parameter_key = $1 AND scope_key = 'global'`, key).Scan(&v)
		} else {
			err = pool.QueryRow(ctx(t), `SELECT v.value::text FROM settings_parameter_versions v JOIN reference_list_items i ON i.id = v.leave_type_id
				WHERE v.parameter_key = $1 AND i.kind = 'leave_type' AND i.name = $2`, key, typeName).Scan(&v)
		}
		if err != nil {
			t.Fatalf("value of %s %q: %v", key, typeName, err)
		}
		return v
	}
	for _, c := range []struct{ key, typeName, want string }{
		{"permohonan.attachment.from_day", "", "3"},
		{"permohonan.attachment.from_day", "Sakit", "3"},
		{"permohonan.backdate.max_work_days", "", "1"},
		{"permohonan.backdate.max_work_days", "Tahunan", "0"},
		{"permohonan.backdate.max_work_days", "Sakit", "3"},
		{"leave.type.max_days_per_request", "", "30"},
		{"leave.type.max_days_per_request", "Menikah", "3"},
		{"leave.annual.days", "", "12"},
		{"leave.annual.carry_over_max_days", "", "0"},
		{"overtime.max_minutes_per_week", "", "1080"},
		{"overtime.holiday_work.half_day_min_percent", "", "50"},
	} {
		if got := value(c.key, c.typeName); got != c.want {
			t.Errorf("%s for %q = %s; want %s", c.key, c.typeName, got, c.want)
		}
	}
}

// towire-r1-s14-F2 (BR13): sick leave has its own attachment threshold. A change of the global value and a second run of
// the seed leave the sick threshold at 3 days.
func TestPostSyncSeedKeepsTheSickAttachmentThreshold(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `UPDATE settings_parameter_versions SET value = '5'::jsonb
		WHERE parameter_key = 'permohonan.attachment.from_day' AND scope_key = 'global'`); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.PostSync(ctx(t), pool, seedDay.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}

	reader := platformsettings.NewReader()
	key := platformsettings.NewKey("permohonan.attachment.from_day")
	sickID := ""
	if err := pool.QueryRow(ctx(t), `SELECT id FROM reference_list_items WHERE kind = 'leave_type' AND code = 'SICK'`).Scan(&sickID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		subject platformsettings.Subject
		want    string
	}{
		{"sick", platformsettings.Subject{LeaveTypeID: sickID}, "3"},
		{"no type", platformsettings.Subject{}, "5"},
	} {
		got, err := reader.Resolve(ctx(t), pool, key, c.subject, seedDay.AddDate(0, 0, 2))
		if err != nil || string(got.Value) != c.want {
			t.Errorf("%s: attachment from_day = %s, %v; want %s", c.name, got.Value, err, c.want)
		}
	}
}

// towire-r2-s3-F1 (BR3): a database that an older run seeded with a period months version that starts in 2000 gets the empty
// range before it filled, so an employee who joined on 1999-12-31 has a period length. A second run writes nothing.
func TestPostSyncSeedFillsAPeriodMonthsVersionThatStartsLate(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `UPDATE settings_parameter_versions SET effective_from = '2000-01-01'::date
		WHERE parameter_key = 'leave.annual.period_months' AND scope_key = 'global'`); err != nil {
		t.Fatal(err)
	}

	fixed, err := seed.PostSync(ctx(t), pool, seedDay.AddDate(0, 0, 1))
	if err != nil || fixed.GlobalVersions != 1 {
		t.Fatalf("run on the old database = %+v, %v; want one global version filled", fixed, err)
	}
	on := time.Date(1999, time.December, 31, 0, 0, 0, 0, time.UTC)
	got, err := platformsettings.NewReader().Resolve(ctx(t), pool, platformsettings.NewKey("leave.annual.period_months"), platformsettings.Subject{}, on)
	if err != nil || string(got.Value) != "12" {
		t.Fatalf("leave.annual.period_months on 1999-12-31 = %s, %v; want 12", got.Value, err)
	}
	again, err := seed.PostSync(ctx(t), pool, seedDay.AddDate(0, 0, 2))
	if err != nil || again.Changed() {
		t.Fatalf("run after the fix = %+v, %v; want nothing written", again, err)
	}
}

// towire-r2-s3-F2 (BR13): the per-type versions do not start on the day of the run. A database where the sick threshold
// version starts on a later day than the global one (an older run) is fixed: after HR changed the global value on day 2,
// a read on day 2 still gives 3 for sick leave, and a fresh run gives 3 before its own day as well.
func TestPostSyncSeedSickThresholdCoversTheHistoryOfAnOlderRun(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	key := platformsettings.NewKey("permohonan.attachment.from_day")
	sickID := ""
	if err := pool.QueryRow(ctx(t), `SELECT id FROM reference_list_items WHERE kind = 'leave_type' AND code = 'SICK'`).Scan(&sickID); err != nil {
		t.Fatal(err)
	}
	reader := platformsettings.NewReader()
	sick := platformsettings.Subject{LeaveTypeID: sickID}
	if got, err := reader.Resolve(ctx(t), pool, key, sick, seedDay.AddDate(0, 0, -10)); err != nil || string(got.Value) != "3" {
		t.Fatalf("sick threshold before the day of the run = %s, %v; want 3 (the version starts on a fixed early date)", got.Value, err)
	}

	// The state of an older run: the sick version starts on day 3, and HR changed the global value to 5 on day 2.
	day2, day3 := seedDay.AddDate(0, 0, 1), seedDay.AddDate(0, 0, 2)
	if _, err := pool.Exec(ctx(t), `UPDATE settings_parameter_versions SET effective_from = $1::date
		WHERE parameter_key = 'permohonan.attachment.from_day' AND scope_key = 'leave_type:' || $2::text`, day3, sickID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `UPDATE settings_parameter_versions SET effective_to = $1::date
		WHERE parameter_key = 'permohonan.attachment.from_day' AND scope_key = 'global'`, day2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ('permohonan.attachment.from_day', 'global', '5'::jsonb, $1::date, now())`, day2); err != nil {
		t.Fatal(err)
	}
	if got, err := reader.Resolve(ctx(t), pool, key, sick, day2); err != nil || string(got.Value) != "5" {
		t.Fatalf("setup: sick threshold on day 2 = %s, %v; want 5 (the gap of the old run)", got.Value, err)
	}

	if _, err := seed.PostSync(ctx(t), pool, day3); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name    string
		subject platformsettings.Subject
		want    string
	}{
		{"sick", sick, "3"},
		{"no type", platformsettings.Subject{}, "5"},
	} {
		got, err := reader.Resolve(ctx(t), pool, key, c.subject, day2)
		if err != nil || string(got.Value) != c.want {
			t.Errorf("%s on day 2: attachment from_day = %s, %v; want %s", c.name, got.Value, err, c.want)
		}
	}
}

// towire-r3-s1-F1 (BR13): the first per-type version of a database is a change of HR (sick threshold 5 from day 3). The
// backfill fills the range before it with the seed value 3, not with the value 5 of that version.
func TestPostSyncSeedBackfillUsesTheSeedValueNotTheFirstVersion(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	key := platformsettings.NewKey("permohonan.attachment.from_day")
	sickID := ""
	if err := pool.QueryRow(ctx(t), `SELECT id FROM reference_list_items WHERE kind = 'leave_type' AND code = 'SICK'`).Scan(&sickID); err != nil {
		t.Fatal(err)
	}
	day2, day3 := seedDay.AddDate(0, 0, 1), seedDay.AddDate(0, 0, 2)

	// The state of an older run: no seed version for the type; HR wrote 5 from day 3 as the first version.
	if _, err := pool.Exec(ctx(t), `DELETE FROM settings_parameter_versions
		WHERE parameter_key = 'permohonan.attachment.from_day' AND scope_key = 'leave_type:' || $1::text`, sickID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx(t), `INSERT INTO settings_parameter_versions (parameter_key, scope_level, leave_type_id, value, effective_from, updated_at)
		VALUES ('permohonan.attachment.from_day', 'leave_type', $1::text, '5'::jsonb, $2::date, now())`, sickID, day3); err != nil {
		t.Fatal(err)
	}

	if _, err := seed.PostSync(ctx(t), pool, day3); err != nil {
		t.Fatal(err)
	}

	reader := platformsettings.NewReader()
	sick := platformsettings.Subject{LeaveTypeID: sickID}
	for _, c := range []struct {
		name string
		on   time.Time
		want string
	}{
		{"day 2", day2, "3"},
		{"day 3", day3, "5"},
	} {
		got, err := reader.Resolve(ctx(t), pool, key, sick, c.on)
		if err != nil || string(got.Value) != c.want {
			t.Errorf("sick threshold on %s = %s, %v; want %s", c.name, got.Value, err, c.want)
		}
	}
}

func TestPostSyncSeedKeepsAnEditOfHR(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	// HR renames a type and closes it; a later run must not undo it.
	if _, err := pool.Exec(ctx(t), `UPDATE reference_list_items SET name = 'Cuti sakit', active = false WHERE kind = 'leave_type' AND code = 'SICK'`); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.PostSync(ctx(t), pool, seedDay.AddDate(0, 1, 0)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM reference_list_items WHERE kind = 'leave_type' AND code = 'SICK' AND name = 'Cuti sakit' AND NOT active`); n != 1 {
		t.Fatalf("the edit of HR was undone")
	}
	if n := count(t, pool, `SELECT count(*) FROM reference_list_items WHERE kind = 'leave_type'`); n != 10 {
		t.Fatalf("items = %d; want 10", n)
	}
}

func TestPostSyncSeedNoAtasanVersion(t *testing.T) {
	pool := freshTimeOffSeed(t)
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM workflow_steps WHERE approver_kind = 'ATASAN'`); n != 0 {
		t.Fatalf("workflow steps with kind ATASAN = %d; want 0 (the command seed-atasan writes them, T89)", n)
	}
}

// TestPostSyncSeedLetsAFreshDatabaseCreateALeaveType is the guard of the 500 that the leave track saw: without the kind row,
// the item create answers an unknown kind.
func TestPostSyncSeedLetsAFreshDatabaseCreateALeaveType(t *testing.T) {
	pool := freshTimeOffSeed(t)
	_, err := referencelist.Create(ctx(t), pool, referencelist.NewItem{Kind: "leave_type", Code: "EARLY", Name: "Sebelum seed"}, "hr@example.test")
	if !errors.Is(err, referencelist.ErrUnknownKind) {
		t.Fatalf("create before the seed = %v; want ErrUnknownKind", err)
	}
	if _, err := seed.PostSync(ctx(t), pool, seedDay); err != nil {
		t.Fatal(err)
	}
	item, err := referencelist.Create(ctx(t), pool, referencelist.NewItem{Kind: "leave_type", Code: "HR_NEW", Name: "Jenis baru"}, "hr@example.test")
	if err != nil {
		t.Fatalf("create after the seed: %v", err)
	}
	if item.Code != "HR_NEW" {
		t.Fatalf("item = %+v", item)
	}
}
