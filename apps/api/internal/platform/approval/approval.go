// Package approval holds what the calendar and privacy-notice modules would copy for a multi-step
// approval (ADR 0038): the effective workflow version, the holders of a permission key, and the
// pure step advance. The definitions stay in Settings and the step instances stay in the owner
// module. The package holds no table, opens no transaction, and never decides a permission: the
// service of the owner module does (RequirePerm and the step key check).
package approval

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// ErrNoWorkflow means that no live version of the process applies to the company on the date.
var ErrNoWorkflow = errors.New("approval: no effective workflow version")

// Step is one step of a workflow version, as the definition holds it.
type Step struct {
	Order int
	// ApproverKind is PERMISSION or ATASAN. ApproverPermission is empty for ATASAN.
	ApproverKind         ApproverKind
	ApproverPermission   string
	EscalationPermission string
	TimeLimitHours       int
}

// Workflow is the effective version of a process with its steps in order.
type Workflow struct {
	VersionID string
	// CompanyID is the company of the version, nil for the all-companies version.
	CompanyID *string
	Steps     []Step
}

// EffectiveWorkflow returns the version of the process that is effective for the company on the
// date: the version of the company, else the all-companies version (Settings BR22). companyID nil
// reads the all-companies version only. It returns ErrNoWorkflow when no version applies, and
// never a value from code (D01).
func EffectiveWorkflow(ctx context.Context, dbtx store.DBTX, processKey string, companyID *string, onDate time.Time) (Workflow, error) {
	q := store.New(dbtx)
	version, err := q.ResolveApprovalWorkflowVersion(ctx, store.ResolveApprovalWorkflowVersionParams{
		ProcessKey: processKey,
		OnDate:     pgtype.Date{Time: time.Date(onDate.Year(), onDate.Month(), onDate.Day(), 0, 0, 0, 0, time.UTC), Valid: true},
		CompanyID:  db.TextFromPtr(companyID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Workflow{}, ErrNoWorkflow
	}
	if err != nil {
		return Workflow{}, fmt.Errorf("approval: resolve workflow %s: %w", processKey, err)
	}
	rows, err := q.ListApprovalWorkflowSteps(ctx, version.ID)
	if err != nil {
		return Workflow{}, fmt.Errorf("approval: list steps of %s: %w", version.ID, err)
	}
	steps := make([]Step, len(rows))
	for i, r := range rows {
		steps[i] = Step{
			Order:                int(r.StepOrder),
			ApproverKind:         ApproverKind(r.ApproverKind),
			ApproverPermission:   r.ApproverPermission.String, // empty for an ATASAN step
			EscalationPermission: r.EscalationPermission,
			TimeLimitHours:       int(r.TimeLimitHours),
		}
	}
	return Workflow{VersionID: version.ID, CompanyID: db.PtrFromText(version.CompanyID), Steps: steps}, nil
}
