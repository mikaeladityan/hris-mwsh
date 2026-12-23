package placement

import (
	"context"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement/store"
)

// The audience modes. They equal the database enum announcement_audience_mode.
const (
	AudienceModeFilters   = "filters"
	AudienceModeEmployees = "employees"
)

// AudienceInput describes who an audience matches on the business date. An empty list in the mode "filters"
// means "no filter on this dimension". The mode "employees" reads EmployeeIDs only.
type AudienceInput struct {
	Mode            string
	BusinessDate    time.Time
	CompanyIDs      []string
	EmployeeTypeIDs []string
	DivisionIDs     []string // each division also matches its descendants
	PositionIDs     []string
	LocationIDs     []string
	EmployeeIDs     []string
	// Limit is the maximum row count. The caller passes the safety limit + 1, so a result longer than the
	// safety limit shows that the audience is too large (announcement S22).
	Limit int32
}

// ResolveAudience returns the ids of the ACTIVE employees that match the audience, in one statement (D09).
// The caller owns the transaction and the limit check.
func ResolveAudience(ctx context.Context, d DBTX, in AudienceInput) ([]string, error) {
	if in.Mode != AudienceModeFilters && in.Mode != AudienceModeEmployees {
		return nil, fmt.Errorf("placement: unknown audience mode %q", in.Mode)
	}
	if in.Limit < 1 {
		return nil, fmt.Errorf("placement: audience limit must be at least 1, got %d", in.Limit)
	}
	ids, err := store.New(d).ResolveAudienceEmployeeIDs(ctx, store.ResolveAudienceEmployeeIDsParams{
		Mode:            in.Mode,
		BusinessDate:    pgDate(dateOf(in.BusinessDate)),
		CompanyIds:      nonNil(in.CompanyIDs),
		EmployeeTypeIds: nonNil(in.EmployeeTypeIDs),
		DivisionIds:     nonNil(in.DivisionIDs),
		PositionIds:     nonNil(in.PositionIDs),
		LocationIds:     nonNil(in.LocationIDs),
		EmployeeIds:     nonNil(in.EmployeeIDs),
		RowLimit:        in.Limit,
	})
	if err != nil {
		return nil, fmt.Errorf("placement: resolve audience: %w", err)
	}
	return ids, nil
}

// nonNil turns a nil slice into an empty one: a nil slice is a SQL NULL, and cardinality(NULL) is NULL.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
