package settings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// The database keeps the scope of a change tied to its target type (migration 00004): a template change
// is global, a workflow change is global or company, a parameter change keeps every level.
func TestAChangeScopeMustMatchItsTargetType(t *testing.T) {
	e := newEnv(t)
	workflowVersion := e.defaultWorkflow()
	maker := e.maker()
	company := e.company("SCP", "Scope Company", true)
	locationType := e.item("location_type", "SCT", "Scope Type", true)
	location := e.location(company, locationType, "SCL", "Scope Location", true)

	insert := func(targetType, level string, companyID, locationID *string) error {
		_, err := e.pool.Exec(context.Background(), `INSERT INTO settings_changes
			(target_type, target_key, action, scope_level, company_id, location_id, effective_from,
			 workflow_version_id, payload, impact, reason, maker_id, updated_at)
			VALUES ($1::settings_target_type, $2, 'create', $3::settings_scope_level, $4, $5, '2027-04-01',
			 $6, '{}'::jsonb, '{}'::jsonb, 'Scope check', $7, now())`,
			targetType, "scope-check."+targetType+"."+level, level, companyID, locationID, workflowVersion, maker.ID)
		return err
	}

	refused := []struct {
		name, targetType, level string
		company, location       *string
	}{
		{"template at a company", "template", "company", &company, nil},
		{"template at a location", "template", "location", nil, &location},
		{"workflow at a location", "workflow", "location", nil, &location},
	}
	for _, c := range refused {
		err := insert(c.targetType, c.level, c.company, c.location)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "settings_changes_target_scope_check" {
			t.Errorf("%s: err = %v, want check violation settings_changes_target_scope_check", c.name, err)
		}
	}

	allowed := []struct {
		name, targetType, level string
		company, location       *string
	}{
		{"template global", "template", "global", nil, nil},
		{"workflow global", "workflow", "global", nil, nil},
		{"workflow at a company", "workflow", "company", &company, nil},
		{"parameter at a location", "parameter", "location", nil, &location},
	}
	for _, c := range allowed {
		if err := insert(c.targetType, c.level, c.company, c.location); err != nil {
			t.Errorf("%s: err = %v, want the insert to pass", c.name, err)
		}
	}
}
