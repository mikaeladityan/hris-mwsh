package schedule

import (
	"context"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// StartDate answers the earliest start date of a new version or assignment and the own primary location (BR55,
// BR57, AC125, AC156). It reads the own data only: no parameter selects another employee. companyID is optional;
// when it is empty the company is the company of the own primary placement. A company outside the access list is 404.
// An account with no employee or no primary placement has no own location, and without a company no date.
func (s *Service) StartDate(ctx context.Context, companyID string) (contract.ResponseScheduleStartDate, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleStartDate{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseScheduleStartDate{}, err
	}
	q := store.New(s.pool)
	var out contract.ResponseScheduleStartDate
	own, err := q.OwnPrimaryLocation(ctx, store.OwnPrimaryLocationParams{
		AccountID: user.ID, OnDate: s.today(), TypeCode: placement.PrimaryTypeCode,
	})
	if err != nil && !isNoRows(err) {
		return out, fmt.Errorf("read primary placement of the actor: %w", err)
	}
	if err == nil && scope.Allows(own.CompanyID) {
		out.OwnLocationId, out.OwnLocationName = ptr(own.LocationID), ptr(own.LocationName)
		if companyID == "" {
			companyID = own.CompanyID
		}
	}
	if companyID == "" {
		return out, nil
	}
	if !scope.Allows(companyID) {
		return contract.ResponseScheduleStartDate{}, httpx.NotFound("Perusahaan tidak ditemukan", "")
	}
	today, err := s.latestToday(ctx, q, companyID)
	if err != nil {
		return out, err
	}
	earliest := contract.ScheduleDate{Time: today.AddDate(0, 0, 1)}
	out.EarliestValidFrom = &earliest
	return out, nil
}
