package settings

import (
	"context"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
)

// Placement is the structure of an employee on a business date: the company of the employee and the
// fields of its effective assignment (organization BR4, BR26). An empty field means that no assignment
// applied on the date, so the level is skipped.
type Placement struct {
	CompanyID      string
	LocationID     string
	DivisionID     string
	PositionID     string
	EmployeeTypeID string
	// WorkArrangementID is the Mode Kerja item of the assignment. It is no Settings level: SubjectOf ignores it.
	WorkArrangementID string
}

// PlacementSource reads the Placement of an employee. platform/placement implements it, and the wiring
// in internal/app passes it in, so this package never imports placement (N3). found is false when the
// employee does not exist.
type PlacementSource interface {
	EffectivePlacement(ctx context.Context, db store.DBTX, employeeID string, businessDate time.Time) (p Placement, found bool, err error)
}

// SubjectOf returns the subject of a read for an employee on the business date (BR26): the employee level, and
// the company, location, division, position, and employee type of the effective assignment of that date. An
// employee with no assignment on the date keeps the employee and company levels. An unknown employee keeps the
// employee level only, which matches no version, so the read falls to the levels below.
func SubjectOf(ctx context.Context, db store.DBTX, src PlacementSource, employeeID string, businessDate time.Time) (Subject, error) {
	subject := Subject{EmployeeID: employeeID}
	p, found, err := src.EffectivePlacement(ctx, db, employeeID, businessDate)
	if err != nil {
		return Subject{}, fmt.Errorf("settings: read placement of %s: %w", employeeID, err)
	}
	if !found {
		return subject, nil
	}
	subject.CompanyID, subject.LocationID, subject.DivisionID = p.CompanyID, p.LocationID, p.DivisionID
	subject.PositionID, subject.EmployeeTypeID = p.PositionID, p.EmployeeTypeID
	return subject, nil
}
