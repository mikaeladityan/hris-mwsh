package overtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Fixture of the job tests (plan T57). It builds on the lifecycle fixture: the same people, the real tables, a fake of the
// attendance reader, and a job service with its own clock. The tests commit real rows, so every row is removed in
// t.Cleanup (L494).

// fakePunches is a fake of the EffectivePunchReader port. It answers only the pairs that the job asked for, so a test
// proves that the job asked for the right dates. calls keeps each batch call.
type fakePunches struct {
	mu    sync.Mutex
	store map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval
	calls [][]attendanceports.EmployeeDate
	err   error
}

func newFakePunches() *fakePunches {
	return &fakePunches{store: map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval{}}
}

// put stores the pairs of an employee under the local date of the first Clock In, as attendance does.
func (p *fakePunches) put(employeeID string, zone *time.Location, pairs ...attendanceports.WorkedInterval) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, pair := range pairs {
		key := attendanceports.NewEmployeeDate(employeeID, localDate(*pair.In, zone))
		p.store[key] = append(p.store[key], pair)
	}
}

func (p *fakePunches) clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.store = map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval{}
}

func (p *fakePunches) EffectivePunches(_ context.Context, _ attendanceports.DBTX, pairs []attendanceports.EmployeeDate) (map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, append([]attendanceports.EmployeeDate(nil), pairs...))
	if p.err != nil {
		return nil, p.err
	}
	out := map[attendanceports.EmployeeDate][]attendanceports.WorkedInterval{}
	for _, key := range pairs {
		if got, ok := p.store[key]; ok {
			out[key] = got
		}
	}
	return out, nil
}

// wib is the zone of the fixture locations (Asia/Jakarta, UTC+7, no daylight saving).
var wib = time.FixedZone("WIB", 7*3600)

type jobEnv struct {
	*lifeEnv
	punches *fakePunches
	hr      []string // accounts that hold overtime:verify
}

func newJobEnv(t *testing.T) *jobEnv {
	t.Helper()
	e := &jobEnv{lifeEnv: newLifeEnv(t), punches: newFakePunches()}
	// The realization rows hold a foreign key to the order. Registered after the order cleanup, so it runs first.
	t.Cleanup(e.cleanupJobs)
	e.hr = []string{e.sintaAcc, e.sinta2}
	hrRole := e.prefix + "hrrole"
	// A role is unique for a division and a position (roles_division_id_position_id_key), so the HR role has its own position.
	hrPosition := e.prefix + "hrpos"
	e.exec(`INSERT INTO positions (id, name, slug, updated_at) VALUES ($1::text, $1::text, $1::text, now())`, hrPosition)
	e.exec(`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES ($1::text, $1::text, $2, $3, ARRAY['overtime:verify', 'company:access:all'], now())`, hrRole, e.prefix+"div", hrPosition)
	e.exec(`UPDATE accounts SET role_id = $1 WHERE id = ANY($2)`, hrRole, e.hr)
	e.delayMinutes("120")
	return e
}

func (e *jobEnv) cleanupJobs() {
	ctx := context.Background()
	statements := []struct {
		sql string
		arg any
	}{
		{`DELETE FROM overtime_realizations WHERE order_id IN (SELECT id FROM overtime_orders WHERE company_id = ANY($1))`, []string{e.company, e.company2}},
	}
	for _, s := range statements {
		if _, err := e.pool.Exec(ctx, s.sql, s.arg); err != nil {
			e.t.Errorf("cleanup: %v\n%s", err, s.sql)
		}
	}
}

// delayMinutes writes the global version of overtime.realization.delay_minutes. The job reads the global level.
func (e *jobEnv) delayMinutes(value string) {
	e.t.Helper()
	e.exec(`INSERT INTO settings_parameters (key, owner_module, name, value_type, value_schema, scope_levels, updated_at)
		VALUES ($1, 'overtime', $1, 'text', '{}'::jsonb, ARRAY['global','company','position']::settings_scope_level[], now())
		ON CONFLICT (key) DO NOTHING`, KeyRealizationDelayMinutes.String())
	// The catalog sync seeds an open global version of this key. The no-overlap constraint refuses a second one. The fixture
	// moves the seeded version to start at delaySeedMoved and puts its own version before it, in one transaction, so a failure
	// leaves the seed whole. t.Cleanup removes the fixture version and moves the seed back (tobo-r5-r5-s0-F1). It deletes no
	// seed row and no version of another fixture.
	ctx := context.Background()
	key := KeyRealizationDelayMinutes.String()
	// Only the open live version is moved: the no-overlap constraint covers live rows only, and a live version has at most one
	// open end per key and scope. The fixture saves both dates of that row (tobo-r6-r6-s0-F1).
	var seedID string
	var seedFrom string
	var seedTo *string
	err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id, effective_from::text, effective_to::text FROM settings_parameter_versions
			WHERE parameter_key = $1 AND scope_level = 'global' AND id NOT LIKE $2
			  AND cancelled_at IS NULL AND effective_to IS NULL AND effective_from < $3::date
			FOR UPDATE`, key, e.prefix+"%", delaySeedMoved).Scan(&seedID, &seedFrom, &seedTo)
		switch {
		case errors.Is(err, pgx.ErrNoRows): // nothing seeded: the fixture version has no rival
		case err != nil:
			return err
		default:
			if _, err = tx.Exec(ctx, `UPDATE settings_parameter_versions SET effective_from = $2::date WHERE id = $1`,
				seedID, delaySeedMoved); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO settings_parameter_versions (id, parameter_key, scope_level, value, effective_from, effective_to, updated_at)
			VALUES ($1, $2, 'global', $3::jsonb, '2020-01-01', $4::date, now())`, e.prefix+"delay", key, value, delaySeedMoved)
		return err
	})
	if err != nil {
		e.t.Fatalf("write the delay version: %v", err)
	}
	e.t.Cleanup(func() {
		err := db.InTx(ctx, e.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `DELETE FROM settings_parameter_versions WHERE id = $1`, e.prefix+"delay"); err != nil {
				return err
			}
			if seedID == "" {
				return nil
			}
			if _, err := tx.Exec(ctx, `UPDATE settings_parameter_versions SET effective_from = $2::date, effective_to = $3::date WHERE id = $1`,
				seedID, seedFrom, seedTo); err != nil {
				return err
			}
			var from string
			var to *string
			if err := tx.QueryRow(ctx, `SELECT effective_from::text, effective_to::text FROM settings_parameter_versions WHERE id = $1`,
				seedID).Scan(&from, &to); err != nil {
				return err
			}
			if from != seedFrom || (to == nil) != (seedTo == nil) || (to != nil && *to != *seedTo) {
				return fmt.Errorf("the seed row is %s..%v, want %s..%v", from, to, seedFrom, seedTo)
			}
			return nil
		})
		if err != nil {
			e.t.Errorf("cleanup: restore the seeded delay version: %v", err)
		}
	})
}

// delaySeedMoved is the date to which a fixture moves the seeded delay version. It lies after every date of the tests.
const delaySeedMoved = "2099-01-01"

// jobsAt returns the job service with a clock fixed at now.
func (e *jobEnv) jobsAt(now time.Time) *jobService {
	e.t.Helper()
	return newJobService(JobConfig{
		Pool: e.pool, Now: func() time.Time { return now }, Settings: settings.NewReader(), Punches: e.punches,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Zone: time.UTC,
	})
}

func (e *jobEnv) realizationCount(orderID string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM overtime_realizations WHERE order_id = $1`, orderID).Scan(&n); err != nil {
		e.t.Fatalf("count realizations: %v", err)
	}
	return n
}

func (e *jobEnv) realizationMinutes(orderID string) (minutes int, intervals string) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(),
		`SELECT proposed_minutes, worked_intervals::text FROM overtime_realizations WHERE order_id = $1`, orderID).Scan(&minutes, &intervals); err != nil {
		e.t.Fatalf("read realization: %v", err)
	}
	return minutes, intervals
}

func (e *jobEnv) stepStatuses(orderID string) []string {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT status FROM overtime_order_steps WHERE order_id = $1 ORDER BY step_order`, orderID)
	if err != nil {
		e.t.Fatalf("read steps: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	// A failed iteration must not give a partial list that hides an extra step (tobo-r1-s6-F2).
	if err := rows.Err(); err != nil {
		e.t.Fatalf("read steps: %v", err)
	}
	return out
}

func inJakarta(date, clockTime string) *time.Time {
	t := jakartaTime(date, clockTime)
	return &t
}

func pairJakarta(date, from, to string) attendanceports.WorkedInterval {
	return attendanceports.WorkedInterval{In: inJakarta(date, from), Out: inJakarta(date, to)}
}
