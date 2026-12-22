package settings_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// checkerPassword is the password of every account that e.checker makes.
const checkerPassword = "Correct-Horse-9!"

// processKey is the workflow process of every change (catalog.go ProcessChangeApproval).
const processKey = "settings.change_approval"

// movingClock is a service clock that a test moves between two requests (AC25).
type movingClock struct{ at atomic.Pointer[time.Time] }

func newMovingClock(t time.Time) *movingClock {
	c := &movingClock{}
	c.set(t)
	return c
}

func (c *movingClock) set(t time.Time) { c.at.Store(&t) }

func (c *movingClock) now() time.Time { return *c.at.Load() }

// stepSpec is one step of a workflow fixture.
type stepSpec struct {
	approver, escalation string
	hours                int
	condition            string
}

// seedApproval inserts the process and the three notification templates with one effective text each.
// The process and the template keys come from the catalog sync in production; a test writes them with
// SQL, as the sync would.
func (e *env) seedApproval() {
	e.t.Helper()
	mustExec(e.t, e.pool, `INSERT INTO workflow_processes (key, name, approver_permissions, conditions, updated_at)
		VALUES ($1, 'Fixture approval', ARRAY['settings:approve'], '{}', now()) ON CONFLICT (key) DO NOTHING`, processKey)
	templates := []struct{ key, placeholders, title, body string }{
		{"settings.change_pending", "maker_name,subject", "Menunggu: {subject}", "{maker_name} mengajukan {subject}."},
		{"settings.change_decided", "checker_name,subject,decision", "Hasil {decision}: {subject}", "{checker_name} memutuskan {subject}: {decision}."},
		{"settings.step_escalated", "maker_name,subject,step_order", "Lewat batas: {subject}", "Langkah {step_order} dari {maker_name}."},
	}
	for _, tpl := range templates {
		mustExec(e.t, e.pool, `INSERT INTO templates (key, name, kind, allowed_placeholders, updated_at)
			VALUES ($1, $1, 'notification', string_to_array($2, ','), now()) ON CONFLICT (key) DO NOTHING`, tpl.key, tpl.placeholders)
		mustExec(e.t, e.pool, `INSERT INTO template_versions (template_key, title, body, effective_from, updated_at)
			VALUES ($1, $2, $3, '2020-01-01', now())`, tpl.key, tpl.title, tpl.body)
	}
}

// workflow inserts a workflow version of the process ("" company means all companies; "" to means open-ended).
func (e *env) workflow(companyID, from, to string, steps ...stepSpec) string {
	e.t.Helper()
	id := queryString(e.t, e.pool, `INSERT INTO workflow_versions (process_key, company_id, effective_from, effective_to, updated_at)
		VALUES ($1, $2, $3::date, $4::date, now()) RETURNING id`, processKey, nullIfEmpty(companyID), from, nullIfEmpty(to))
	for i, s := range steps {
		mustExec(e.t, e.pool, `INSERT INTO workflow_steps (version_id, step_order, approver_permission, escalation_permission, condition, time_limit_hours)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, i+1, s.approver, s.escalation, nullIfEmpty(s.condition), s.hours)
	}
	return id
}

// defaultWorkflow seeds the approval fixtures and the all-companies version with the one seeded step (N4).
func (e *env) defaultWorkflow() string {
	e.t.Helper()
	e.seedApproval()
	return e.workflow("", "2020-01-01", "", stepSpec{rbac.SettingsApprove, rbac.CompanyAccessAll, 72, ""})
}

// checker is an account that holds the keys and has a real password. Its stored role holds the same keys
// as its token, so the notification query, which reads the database, agrees with the guard, which reads
// the token. The fixture role of e.staff sits on a system position, which holds every key.
func (e *env) checker(perms ...string) actor {
	e.t.Helper()
	a := e.staff(perms...)
	hash, err := auth.HashPassword(checkerPassword)
	if err != nil {
		e.t.Fatal(err)
	}
	n := e.seq.Add(1)
	division := e.division("checker-div-"+strconv.FormatInt(n, 10), "")
	position := e.position("checker-pos-" + strconv.FormatInt(n, 10))
	role := queryString(e.t, e.pool, `INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4::text[], now()) RETURNING id`, "checker-role-"+strconv.FormatInt(n, 10), division, position, perms)
	mustExec(e.t, e.pool, `UPDATE accounts SET password = $1, role_id = $2 WHERE id = $3`, hash, role, a.ID)
	return a
}

// approver may read and decide, at every company.
func (e *env) approver() actor {
	return e.checker(rbac.SettingsRead, rbac.SettingsApprove, rbac.CompanyAccessAll)
}

func changePath(id string) string { return "/api/app/settings/changes/" + id }

func (e *env) approve(a actor, id, password string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, changePath(id)+"/approve", a.Token,
		map[string]any{"password": password, "idempotency_key": e.newKey()})
}

func (e *env) reject(a actor, id, note string) *httptest.ResponseRecorder {
	e.t.Helper()
	body := map[string]any{"idempotency_key": e.newKey()}
	if note != "" {
		body["note"] = note
	}
	return e.do(http.MethodPost, changePath(id)+"/reject", a.Token, body)
}

// submitted posts a version, checks 202, and returns the pending change.
func (e *env) submitted(a actor, key string, body map[string]any) contract.ResponseSettingsChange {
	e.t.Helper()
	rec := e.create(a, key, body)
	wantStatus(e.t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(e.t, rec, &c)
	return c
}

// changeRow is a stored change.
type changeRow struct {
	Status      string
	CurrentStep int
	Steps       int
}

func (e *env) changeRowByID(id string) changeRow {
	e.t.Helper()
	var r changeRow
	err := e.pool.QueryRow(context.Background(), `SELECT c.status::text, c.current_step,
		(SELECT count(*)::int FROM settings_change_steps s WHERE s.change_id = c.id AND s.status <> 'skipped')
		FROM settings_changes c WHERE c.id = $1`, id).Scan(&r.Status, &r.CurrentStep, &r.Steps)
	if err != nil {
		e.t.Fatalf("change %s: %v", id, err)
	}
	return r
}

func (e *env) notificationsOf(accountID string) int {
	e.t.Helper()
	return queryInt(e.t, e.pool, `SELECT count(*)::int FROM notifications WHERE account_id = $1`, accountID)
}

// holdScopeLock takes the parameter scope lock in a separate transaction and returns the commit function.
func (e *env) holdScopeLock(lockKey string) (release func()) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::int, hashtext($2::text))`, scopeLockNamespace, lockKey); err != nil {
		e.t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			e.t.Fatal(err)
		}
	}
}

// waitForRowWaiter blocks until one session of this database waits on a row lock.
func (e *env) waitForRowWaiter() {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n := queryInt(e.t, e.pool, `SELECT count(*)::int FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND wait_event = 'transactionid'`)
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("no session waits on a row lock")
}

// sensitive registers a sensitive decimal entry at the given levels.
func (e *env) sensitive(key string, levels ...string) string {
	e.t.Helper()
	return e.parameter(key, "decimal", `{"type":"number","minimum":0,"maximum":100}`, `{"minimum":0,"maximum":100}`, true, levels...)
}
