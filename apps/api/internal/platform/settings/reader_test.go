package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "settings"))
}

// Fixture keys of N3: registered here, in a _test.go file, never in production code.
var (
	keyMaxItems = settings.NewKey("test.max_items")
	keyRate     = settings.NewKey("test.rate")
)

func TestFixtureKeysRegisterInARegistry(t *testing.T) {
	reg := settings.NewRegistry()
	for _, k := range []settings.Key{keyMaxItems, keyRate} {
		err := reg.AddParameter(settings.Parameter{
			Key: k, OwnerModule: "test", Name: k.String(), ValueType: settings.ValueInteger,
			ValueSchema: json.RawMessage(`{"type":"integer"}`),
			ScopeLevels: []settings.ScopeLevel{settings.LevelGlobal, settings.LevelDivision},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := len(reg.Parameters()); got != 2 {
		t.Fatalf("registered = %d, want 2", got)
	}
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func ptr(s string) *string { return &s }

type version struct {
	id        string
	key       settings.Key
	level     settings.ScopeLevel
	scopeID   string
	value     int
	from      time.Time
	to        *time.Time
	cancelled bool
}

func exec(t *testing.T, pool pgxExecer, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("fixture: %v\n%s", err, sql)
	}
}

type pgxExecer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// reset empties every table of the fixtures, children first. It runs before and after each test.
func reset(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	clean := func() {
		exec(t, pool, `DELETE FROM settings_parameter_versions`)
		dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
		exec(t, pool, `DELETE FROM locations`)
		exec(t, pool, `DELETE FROM companies`)
		exec(t, pool, `DELETE FROM reference_list_items`)
		exec(t, pool, `DELETE FROM settings_parameters WHERE owner_module = 'test'`)
		dbtest.ResetAccessData(t, pool)
	}
	clean()
	t.Cleanup(clean)
	for _, k := range []settings.Key{keyMaxItems, keyRate} {
		exec(t, pool, `INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
			VALUES ($1, 'test', $1, 'integer', '{"type":"integer"}', '{global,company,location,division,position,employee_type,leave_type,employee}', now())`, k.String())
	}
	return pool
}

func seedVersion(t *testing.T, pool pgxExecer, v version) {
	t.Helper()
	var company, location, division, position, employeeType, employee, leaveType *string
	switch v.level {
	case settings.LevelLeaveType:
		leaveType = ptr(v.scopeID)
	case settings.LevelEmployee:
		employee = ptr(v.scopeID)
	case settings.LevelCompany:
		company = ptr(v.scopeID)
	case settings.LevelLocation:
		location = ptr(v.scopeID)
	case settings.LevelDivision:
		division = ptr(v.scopeID)
	case settings.LevelPosition:
		position = ptr(v.scopeID)
	case settings.LevelEmployeeType:
		employeeType = ptr(v.scopeID)
	}
	var cancelledAt *time.Time
	if v.cancelled {
		now := time.Now()
		cancelledAt = &now
	}
	exec(t, pool, `INSERT INTO settings_parameter_versions
		(id, parameter_key, scope_level, company_id, location_id, division_id, position_id, employee_type_id, employee_id, leave_type_id, value, effective_from, effective_to, cancelled_at, updated_at)
		VALUES ($1, $2, $3::settings_scope_level, $4, $5, $6, $7, $8, $13, $14, $9::jsonb, $10, $11, $12, now())`,
		v.id, v.key.String(), string(v.level), company, location, division, position, employeeType,
		fmt.Sprint(v.value), v.from, v.to, cancelledAt, employee, leaveType)
}

// seedScopes inserts the rows that the scope columns point to: one of each level.
func seedScopes(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	exec(t, pool, `INSERT INTO companies (id, code, legal_name, updated_at) VALUES ('co1', 'CO1', 'Company One', now())`)
	// The kind row 'leave_type' comes from the catalog sync in production; the fixture adds it itself.
	exec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ('leave_type') ON CONFLICT (kind) DO NOTHING`)
	exec(t, pool, `INSERT INTO reference_list_items (id, kind, code, name, updated_at) VALUES
		('lt1', 'location_type', 'LT1', 'Type', now()), ('et1', 'employee_type', 'ET1', 'Type', now()),
		('lv1', 'leave_type', 'LV1', 'Leave', now())`)
	exec(t, pool, `INSERT INTO locations (id, company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ('loc1', 'co1', 'LOC1', 'Place', 'lt1', 'Asia/Jakarta', now())`)
	rank := 10
	dbtest.SeedPosition(t, pool, "P", &rank, false)
	dbtest.SeedDivision(t, pool, "D", "")
	// Two employees of company co1, for the employee scope level (E-AC29). Each owns an account.
	dbtest.SeedBase(t, pool, nil)
	for i, id := range []string{"emp1", "emp2"} {
		dbtest.SeedAccount(t, pool, "acc-"+id, "ACTIVE", "role")
		exec(t, pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
			VALUES ($1, $2, 'co1', $3, 'ACTIVE', 'Employee', '2026-01-01', now())`, id, fmt.Sprintf("CO1202601010%04d", i+1), "acc-"+id)
	}
}

func resolve(t *testing.T, r *settings.Reader, db store.DBTX, key settings.Key, s settings.Subject, on time.Time) settings.Resolved {
	t.Helper()
	got, err := r.Resolve(context.Background(), db, key, s, on)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return got
}

func wantValue(t *testing.T, got settings.Resolved, value int, versionID string) {
	t.Helper()
	if string(got.Value) != fmt.Sprint(value) || got.VersionID != versionID {
		t.Fatalf("got value %s version %q, want value %d version %q", got.Value, got.VersionID, value, versionID)
	}
}

var jan1 = day(2027, 1, 1)

// AC6: a division version beats the global version.
func TestResolvePrefersTheDivisionOverGlobal(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{DivisionID: "D"}, day(2027, 1, 2))

	wantValue(t, got, 7, "d7")
}

// AC7: with only a global version the reader returns it.
func TestResolveFallsBackToGlobal(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{DivisionID: "D"}, day(2027, 1, 2))

	wantValue(t, got, 5, "g5")
}

// AC8: a position version beats a division version.
func TestResolvePrefersThePositionOverTheDivision(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	seedVersion(t, pool, version{id: "p9", key: keyMaxItems, level: settings.LevelPosition, scopeID: "P", value: 9, from: jan1})

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{DivisionID: "D", PositionID: "P"}, day(2027, 1, 2))

	wantValue(t, got, 9, "p9")
}

// BR5: the order is employee type, position, division, location, company, global. Each case keeps the
// levels from its own level down, so the first level wins.
func TestResolveFollowsTheLevelOrder(t *testing.T) {
	levels := []struct {
		level   settings.ScopeLevel
		scopeID string
	}{
		{settings.LevelEmployee, "emp1"}, // E-AC29: the employee level is the most specific
		{settings.LevelLeaveType, "lv1"},
		{settings.LevelEmployeeType, "et1"},
		{settings.LevelPosition, "P"},
		{settings.LevelDivision, "D"},
		{settings.LevelLocation, "loc1"},
		{settings.LevelCompany, "co1"},
		{settings.LevelGlobal, ""},
	}
	subject := settings.Subject{EmployeeID: "emp1", CompanyID: "co1", LocationID: "loc1", DivisionID: "D", PositionID: "P", EmployeeTypeID: "et1", LeaveTypeID: "lv1"}
	for start := range levels {
		t.Run(string(levels[start].level), func(t *testing.T) {
			pool := reset(t)
			seedScopes(t, pool)
			for _, l := range levels[start:] {
				seedVersion(t, pool, version{id: "v-" + string(l.level), key: keyMaxItems, level: l.level, scopeID: l.scopeID, value: 1, from: jan1})
			}

			got := resolve(t, settings.NewReader(), pool, keyMaxItems, subject, day(2027, 1, 2))

			if want := "v-" + string(levels[start].level); got.VersionID != want {
				t.Fatalf("version = %q, want %q", got.VersionID, want)
			}
		})
	}
}

// TestScopePriorityPairs (top1-s0-F11, settings/delta-time-off.md §2): each pair of neighbor levels
// holds a different value, and the reader returns the value of the higher level of the pair. A wrong
// order of `employee`, `leave_type`, and `employee_type` fails here.
func TestScopePriorityPairs(t *testing.T) {
	order := []struct {
		level   settings.ScopeLevel
		scopeID string
	}{
		{settings.LevelEmployee, "emp1"},
		{settings.LevelLeaveType, "lv1"},
		{settings.LevelEmployeeType, "et1"},
		{settings.LevelPosition, "P"},
		{settings.LevelDivision, "D"},
		{settings.LevelLocation, "loc1"},
		{settings.LevelCompany, "co1"},
		{settings.LevelGlobal, ""},
	}
	subject := settings.Subject{EmployeeID: "emp1", CompanyID: "co1", LocationID: "loc1", DivisionID: "D", PositionID: "P", EmployeeTypeID: "et1", LeaveTypeID: "lv1"}
	for i := 0; i+1 < len(order); i++ {
		high, low := order[i], order[i+1]
		t.Run(string(high.level)+"_over_"+string(low.level), func(t *testing.T) {
			pool := reset(t)
			seedScopes(t, pool)
			seedVersion(t, pool, version{id: "high", key: keyMaxItems, level: high.level, scopeID: high.scopeID, value: 11, from: jan1})
			seedVersion(t, pool, version{id: "low", key: keyMaxItems, level: low.level, scopeID: low.scopeID, value: 22, from: jan1})

			got := resolve(t, settings.NewReader(), pool, keyMaxItems, subject, day(2027, 1, 2))

			wantValue(t, got, 11, "high")
		})
	}
}

// A leave type version does not apply when the subject names no leave type.
func TestResolveSkipsTheLeaveTypeLevelWithoutALeaveType(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	seedVersion(t, pool, version{id: "lv9", key: keyMaxItems, level: settings.LevelLeaveType, scopeID: "lv1", value: 9, from: jan1})

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{EmployeeTypeID: "et1"}, day(2027, 1, 2))

	wantValue(t, got, 5, "g5")
}

// E-AC29: a version at the scope of employee emp1 does not apply to employee emp2.
func TestE_AC29_AnEmployeeVersionDoesNotApplyToAnotherEmployee(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	seedVersion(t, pool, version{id: "e1", key: keyMaxItems, level: settings.LevelEmployee, scopeID: "emp1", value: 11, from: jan1})
	reader := settings.NewReader()

	forOwner := resolve(t, reader, pool, keyMaxItems, settings.Subject{EmployeeID: "emp1"}, day(2027, 1, 2))
	forOther := resolve(t, reader, pool, keyMaxItems, settings.Subject{EmployeeID: "emp2"}, day(2027, 1, 2))

	wantValue(t, forOwner, 11, "e1")
	wantValue(t, forOther, 5, "g5")
}

// AC9: a division without its own version uses the nearest ancestor. AC10: its own version wins.
func TestResolveUsesTheNearestAncestorDivision(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	dbtest.SeedDivision(t, pool, "C", "D")
	dbtest.SeedDivision(t, pool, "G", "C")
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	r := settings.NewReader()
	on := day(2027, 1, 2)

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "C"}, on), 7, "d7")
	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "G"}, on), 7, "d7")

	seedVersion(t, pool, version{id: "c8", key: keyMaxItems, level: settings.LevelDivision, scopeID: "C", value: 8, from: jan1})
	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "C"}, on), 8, "c8")
	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "G"}, on), 8, "c8")
	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "D"}, on), 7, "d7")
}

// An ancestor division still beats the lower levels (location, company, global).
func TestResolveAncestorDivisionBeatsLowerLevels(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	dbtest.SeedDivision(t, pool, "C", "D")
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	seedVersion(t, pool, version{id: "co3", key: keyMaxItems, level: settings.LevelCompany, scopeID: "co1", value: 3, from: jan1})

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{CompanyID: "co1", DivisionID: "C"}, day(2027, 1, 2))

	wantValue(t, got, 7, "d7")
}

// A soft-deleted division gives no value of its own; the chain goes on to its parent.
func TestResolveSkipsADeletedDivisionAndContinuesUp(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	dbtest.SeedDivision(t, pool, "C", "D")
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	seedVersion(t, pool, version{id: "c8", key: keyMaxItems, level: settings.LevelDivision, scopeID: "C", value: 8, from: jan1})
	exec(t, pool, `UPDATE divisions SET deleted_at = now() WHERE id = 'C'`)

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{DivisionID: "C"}, day(2027, 1, 2))

	wantValue(t, got, 7, "d7")
}

// A division id that the database lacks adds no level; the lower levels still answer.
func TestResolveIgnoresAnUnknownDivision(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{DivisionID: "missing"}, day(2027, 1, 2))

	wantValue(t, got, 5, "g5")
}

// AC11: a version without an end date still answers months later, with its id.
func TestResolveReturnsTheValueAndVersionIDLater(t *testing.T) {
	pool := reset(t)
	seedVersion(t, pool, version{id: "V1", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})

	got := resolve(t, settings.NewReader(), pool, keyMaxItems, settings.Subject{}, day(2027, 3, 1))

	wantValue(t, got, 5, "V1")
}

// AC12: no covering version means an error, never a value from code.
func TestResolveReturnsErrNoValueWhenNothingCovers(t *testing.T) {
	pool := reset(t)
	seedVersion(t, pool, version{id: "V1", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	r := settings.NewReader()

	_, err := r.Resolve(context.Background(), pool, keyMaxItems, settings.Subject{}, day(2026, 6, 1))
	if !errors.Is(err, settings.ErrNoValue) {
		t.Fatalf("before the start: err = %v, want ErrNoValue", err)
	}
	if !strings.Contains(err.Error(), "test.max_items") {
		t.Fatalf("the error must name the key: %v", err)
	}
	_, err = r.Resolve(context.Background(), pool, keyRate, settings.Subject{}, day(2027, 1, 2))
	if !errors.Is(err, settings.ErrNoValue) {
		t.Fatalf("a key with no version: err = %v, want ErrNoValue", err)
	}
}

// The end date is exclusive, as in the daterange of the exclusion constraint.
func TestResolveTreatsTheEndDateAsExclusive(t *testing.T) {
	pool := reset(t)
	end := day(2027, 2, 1)
	seedVersion(t, pool, version{id: "V1", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1, to: &end})
	r := settings.NewReader()

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{}, day(2027, 1, 31)), 5, "V1")
	if _, err := r.Resolve(context.Background(), pool, keyMaxItems, settings.Subject{}, end); !errors.Is(err, settings.ErrNoValue) {
		t.Fatalf("on the end date: err = %v, want ErrNoValue", err)
	}
}

// BR8 note: a cancelled version never applies; the reader ignores it and uses the next level.
func TestResolveNeverReturnsACancelledVersion(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	seedVersion(t, pool, version{id: "d7x", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1, cancelled: true})
	r := settings.NewReader()

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "D"}, day(2027, 1, 2)), 5, "g5")

	// A cancel after the first read must show too: the update raises the revision.
	exec(t, pool, `UPDATE settings_parameter_versions SET cancelled_at = now(), updated_at = now() WHERE id = 'g5'`)
	if _, err := r.Resolve(context.Background(), pool, keyMaxItems, settings.Subject{DivisionID: "D"}, day(2027, 1, 2)); !errors.Is(err, settings.ErrNoValue) {
		t.Fatalf("after the cancel: err = %v, want ErrNoValue", err)
	}
}

// AC41: a version committed for tomorrow is read on tomorrow, though today's value is cached.
func TestResolveSeesAVersionCommittedForTomorrow(t *testing.T) {
	pool := reset(t)
	seedVersion(t, pool, version{id: "old", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	r := settings.NewReader()
	today, tomorrow := day(2027, 1, 2), day(2027, 1, 3)
	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{}, today), 5, "old")

	// The service does this in one transaction: close the open version, then insert the new one.
	exec(t, pool, `UPDATE settings_parameter_versions SET effective_to = $1, updated_at = now() WHERE id = 'old'`, tomorrow)
	seedVersion(t, pool, version{id: "new", key: keyMaxItems, level: settings.LevelGlobal, value: 8, from: tomorrow})

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{}, tomorrow), 8, "new")
	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{}, today), 5, "old")
}

// AC51: a cached ancestor chain drops when the division moves under another parent.
func TestResolveDropsTheCachedAncestorChainOnADivisionMove(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	dbtest.SeedDivision(t, pool, "C", "D")
	dbtest.SeedDivision(t, pool, "E", "")
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	seedVersion(t, pool, version{id: "e11", key: keyMaxItems, level: settings.LevelDivision, scopeID: "E", value: 11, from: jan1})
	r := settings.NewReader()
	on := day(2027, 1, 2)
	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "C"}, on), 7, "d7")

	exec(t, pool, `UPDATE divisions SET parent_id = 'E', updated_at = now() WHERE id = 'C'`)

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "C"}, on), 11, "e11")
}

// A new division is a miss in the cached map: the insert raises the revision, so it resolves.
func TestResolveSeesANewDivision(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	r := settings.NewReader()
	on := day(2027, 1, 2)
	if _, err := r.Resolve(context.Background(), pool, keyMaxItems, settings.Subject{DivisionID: "N"}, on); !errors.Is(err, settings.ErrNoValue) {
		t.Fatalf("err = %v, want ErrNoValue", err)
	}

	dbtest.SeedDivision(t, pool, "N", "D")

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "N"}, on), 7, "d7")
}

// countingDB records each statement that the reader sends.
type countingDB struct {
	store.DBTX
	mu   sync.Mutex
	sqls []string
}

func (c *countingDB) record(sql string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sqls = append(c.sqls, sql)
}

func (c *countingDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	c.record(sql)
	return c.DBTX.Exec(ctx, sql, args...)
}

func (c *countingDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.record(sql)
	return c.DBTX.Query(ctx, sql, args...)
}

func (c *countingDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.record(sql)
	return c.DBTX.QueryRow(ctx, sql, args...)
}

func (c *countingDB) take() (revision, other int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.sqls {
		if strings.Contains(s, "FROM settings_revision") {
			revision++
		} else {
			other++
		}
	}
	c.sqls = nil
	return revision, other
}

// D10: a cache hit costs one revision query and no resolve query.
func TestResolveServesASecondReadWithOneRevisionQuery(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	db := &countingDB{DBTX: pool}
	r := settings.NewReader()
	on := day(2027, 1, 2)

	wantValue(t, resolve(t, r, db, keyMaxItems, settings.Subject{DivisionID: "D"}, on), 7, "d7")
	if rev, other := db.take(); rev != 1 || other == 0 {
		t.Fatalf("first read: revision queries = %d, other = %d; want 1 and more than 0", rev, other)
	}

	wantValue(t, resolve(t, r, db, keyMaxItems, settings.Subject{DivisionID: "D"}, on), 7, "d7")
	if rev, other := db.take(); rev != 1 || other != 0 {
		t.Fatalf("second read: revision queries = %d, other = %d; want 1 and 0", rev, other)
	}

	// Another subject and another date of the same key also hit the cache.
	wantValue(t, resolve(t, r, db, keyMaxItems, settings.Subject{}, day(2027, 6, 1)), 5, "g5")
	if rev, other := db.take(); rev != 1 || other != 0 {
		t.Fatalf("other subject: revision queries = %d, other = %d; want 1 and 0", rev, other)
	}

	// Another key is a miss for that key only.
	_, _ = r.Resolve(context.Background(), db, keyRate, settings.Subject{}, on)
	if rev, other := db.take(); rev != 1 || other == 0 {
		t.Fatalf("other key: revision queries = %d, other = %d; want 1 and more than 0", rev, other)
	}
}

// D09: ResolveMany reads the revision once for the whole list, answers like Resolve, and marks a missing value with a nil Value.
func TestResolveManyReadsTheRevisionOnce(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	db := &countingDB{DBTX: pool}
	r := settings.NewReader()
	on := day(2027, 1, 2)
	requests := []settings.Request{
		{Key: keyMaxItems, Subject: settings.Subject{DivisionID: "D"}},
		{Key: keyMaxItems, Subject: settings.Subject{}},
		{Key: keyRate, Subject: settings.Subject{}},
		{Key: keyMaxItems, Subject: settings.Subject{DivisionID: "D"}},
	}

	got, err := r.ResolveMany(context.Background(), db, requests, on)
	if err != nil {
		t.Fatalf("ResolveMany: %v", err)
	}

	if rev, _ := db.take(); rev != 1 {
		t.Fatalf("revision queries = %d; want 1 for four lookups", rev)
	}
	wantValue(t, got[0], 7, "d7")
	wantValue(t, got[1], 5, "g5")
	if got[2].Value != nil {
		t.Fatalf("a key with no version must give a nil Value, got %s", got[2].Value)
	}
	wantValue(t, got[3], 7, "d7")
}

// A writer that reads its own uncommitted version and rolls back must not leave that value in the
// cache: the next committed write reaches the same revision number.
func TestResolveDoesNotKeepAValueOfARolledBackTransaction(t *testing.T) {
	pool := reset(t)
	r := settings.NewReader()
	on := day(2027, 1, 2)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seedVersion(t, tx, version{id: "ghost", key: keyMaxItems, level: settings.LevelGlobal, value: 99, from: jan1})
	wantValue(t, resolve(t, r, tx, keyMaxItems, settings.Subject{}, on), 99, "ghost")
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	seedVersion(t, pool, version{id: "real", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{}, on), 5, "real")
}

// Many readers and a writer at once: the race detector must stay quiet and the last write must show.
func TestResolveIsSafeForConcurrentUse(t *testing.T) {
	pool := reset(t)
	seedScopes(t, pool)
	seedVersion(t, pool, version{id: "g5", key: keyMaxItems, level: settings.LevelGlobal, value: 5, from: jan1})
	r := settings.NewReader()
	on := day(2027, 1, 2)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 30 {
				if _, err := r.Resolve(context.Background(), pool, keyMaxItems, settings.Subject{DivisionID: "D"}, on); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	for i := range 5 {
		dbtest.SeedDivision(t, pool, fmt.Sprintf("X%d", i), "D")
	}
	seedVersion(t, pool, version{id: "d7", key: keyMaxItems, level: settings.LevelDivision, scopeID: "D", value: 7, from: jan1})
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	wantValue(t, resolve(t, r, pool, keyMaxItems, settings.Subject{DivisionID: "X4"}, on), 7, "d7")
}
