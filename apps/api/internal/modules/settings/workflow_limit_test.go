package settings_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func (e *env) workflowBodyWithLimit(hours int, from string) map[string]any {
	return map[string]any{
		"company_id": nil, "effective_from": from, "reason": "Batas waktu", "idempotency_key": e.newKey(),
		"steps": []map[string]any{{"approver_permission": rbac.SettingsApprove, "escalation_permission": rbac.CompanyAccessAll, "condition": nil, "time_limit_hours": hours}},
	}
}

// BR21: the time limit of a step is 1 to 720 hours.
func TestAWorkflowStepTimeLimitOutsideOneToSevenHundredTwentyHoursAnswers422(t *testing.T) { // BR21
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.maker()
	path := "/api/app/settings/workflows/" + processKey + "/versions"

	for _, hours := range []int{-1, 0, 721} {
		wantError(t, e.do(http.MethodPost, path, maker.Token, e.workflowBodyWithLimit(hours, "2027-04-01")), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes WHERE target_type = 'workflow'`); n != 0 {
		t.Fatalf("%d workflow changes after refused limits, want 0", n)
	}

	// The boundary values are accepted: 1 and 720.
	wantStatus(t, e.do(http.MethodPost, path, maker.Token, e.workflowBodyWithLimit(1, "2027-04-01")), http.StatusAccepted)
	first := queryString(t, e.pool, `SELECT id FROM settings_changes WHERE target_type = 'workflow'`)
	wantStatus(t, e.reject(e.approver(), first, ""), http.StatusOK)
	wantStatus(t, e.do(http.MethodPost, path, maker.Token, e.workflowBodyWithLimit(720, "2027-05-01")), http.StatusAccepted)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes WHERE target_type = 'workflow'`); n != 2 {
		t.Fatalf("%d workflow changes, want 2 (limits 1 and 720)", n)
	}
}

// BR15: the database refuses a step decided by the maker of the change.
func TestTheDatabaseRefusesAStepDecidedByTheMaker(t *testing.T) { // BR15
	e := newEnv(t)
	workflowVersion := e.defaultWorkflow()
	maker := e.maker()
	other := e.maker()
	changeID := queryString(t, e.pool, `INSERT INTO settings_changes
		(target_type, target_key, action, scope_level, effective_from, workflow_version_id, payload, impact, reason, maker_id, updated_at)
		VALUES ('parameter', 'step-check.key', 'create', 'global', '2027-04-01', $1, '{}'::jsonb, '{}'::jsonb, 'Step check', $2, now())
		RETURNING id`, workflowVersion, maker.ID)

	insert := func(order int, decider string) error {
		_, err := e.pool.Exec(context.Background(), `INSERT INTO settings_change_steps
			(change_id, step_order, approver_permission, escalation_permission, time_limit_hours, status, maker_id, decided_by, decided_at, updated_at)
			VALUES ($1, $2, 'settings:approve', 'company:access:all', 24, 'approved', $3, $4, now(), now())`,
			changeID, order, maker.ID, decider)
		return err
	}

	err := insert(1, maker.ID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "settings_change_steps_not_maker_check" {
		t.Fatalf("err = %v, want check violation settings_change_steps_not_maker_check", err)
	}
	if err := insert(2, other.ID); err != nil {
		t.Fatalf("a step decided by another account: %v, want the insert to pass", err)
	}
}
