package placement

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Source reads the structure of an employee for the Settings reader (BR26). It implements
// settings.PlacementSource, so platform/settings never imports this package: internal/app passes it in (N3).
type Source struct{}

var _ settings.PlacementSource = Source{}

// EffectivePlacement returns the company of the employee and the effective assignment of the business date: the
// live row that applies on the date with the highest priority (BR4). found is false for an unknown employee. With
// no row on the date, only the company is set.
func (Source) EffectivePlacement(ctx context.Context, d dbstore.DBTX, employeeID string, businessDate time.Time) (settings.Placement, bool, error) {
	row, err := store.New(d).GetEffectivePlacement(ctx, store.GetEffectivePlacementParams{
		ID: employeeID, BusinessDate: pgDate(dateOf(businessDate)),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return settings.Placement{}, false, nil
	}
	if err != nil {
		return settings.Placement{}, false, fmt.Errorf("placement: read effective placement: %w", err)
	}
	return settings.Placement{
		CompanyID:      row.CompanyID,
		LocationID:     row.LocationID,
		DivisionID:     row.DivisionID,
		PositionID:     row.PositionID,
		EmployeeTypeID: row.EmployeeTypeID,
		// The Mode Kerja item (Data Master list work_arrangement) of the assignment. The schedule reader maps it
		// to a work place (schedule BR47, BR48, plan N24). Settings ignores it.
		WorkArrangementID: row.WorkArrangementID,
	}, true, nil
}
