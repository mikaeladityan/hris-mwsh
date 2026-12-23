package schedule

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// RosterListQuery is the validated query of GET /rosters. The handler fills the defaults.
type RosterListQuery struct {
	LocationID, CompanyID, Status string
	PeriodFrom, PeriodTo          *pgtype.Date
	Page, Take                    int32
	Echo                          contract.QueryEcho
}

// ListRosters answers one page of the roster revisions inside the company scope (BR21). The access rule of
// authorizeLocation applies to each row: an actor without schedule:manage, :roster:lock, or :roster:approve sees the
// location of its own effective placement only, and an actor with no placement sees no row (BR24, AC44).
func (s *Service) ListRosters(ctx context.Context, in RosterListQuery) (contract.ResponseScheduleRosterList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseScheduleRosterList{}, err
	}
	all, ids, err := s.listScope(ctx)
	if err != nil {
		return contract.ResponseScheduleRosterList{}, err
	}
	q := store.New(s.pool)
	params := store.ListRostersParams{
		ScopeAll: all, CompanyIds: ids, LocationID: in.LocationID, CompanyID: in.CompanyID, Status: in.Status,
		Skip: skipOf(in.Page, in.Take), Take: in.Take,
	}
	if in.PeriodFrom != nil {
		params.PeriodFrom = *in.PeriodFrom
	}
	if in.PeriodTo != nil {
		params.PeriodTo = *in.PeriodTo
	}
	if !rbac.HasPerm(user, rbac.ScheduleManage) && !rbac.HasPerm(user, rbac.ScheduleRosterLock) && !rbac.HasPerm(user, rbac.ScheduleRosterApprove) {
		params.RestrictLocation = true
		own, err := q.ActorPlacementLocation(ctx, store.ActorPlacementLocationParams{AccountID: user.ID, OnDate: s.today()})
		if err != nil && !isNoRows(err) {
			return contract.ResponseScheduleRosterList{}, fmt.Errorf("read placement of the actor: %w", err)
		}
		params.OwnLocationID = own
	}
	rows, err := q.ListRosters(ctx, params)
	if err != nil {
		return contract.ResponseScheduleRosterList{}, fmt.Errorf("list rosters: %w", err)
	}
	out := contract.ResponseScheduleRosterList{
		Items: make([]contract.ResponseScheduleRosterListItem, 0, len(rows)), Page: int(in.Page), Take: int(in.Take), Query: in.Echo,
	}
	for _, r := range rows {
		out.Items = append(out.Items, contract.ResponseScheduleRosterListItem{
			Id: r.ID, RevisionNo: int(r.RevisionNo), RevisionKind: contract.ScheduleRevisionKind(r.RevisionKind),
			Status: contract.ScheduleRosterStatus(r.Status), IsCurrent: r.IsCurrent, EmployeeCount: int(r.EmployeeCount),
			PeriodStart: openapi_types.Date{Time: r.PeriodStart.Time}, PeriodEnd: openapi_types.Date{Time: r.PeriodEnd.Time},
			Location: contract.ScheduleLocationRef{Id: r.LocationID, Code: r.LocationCode, Name: r.LocationName, CompanyId: r.CompanyID, TimeZone: r.TimeZone},
		})
		out.Total = int(r.Total)
	}
	return out, nil
}

// GetRosterRevision answers a roster, or another revision of the same chain when revision is set. The access rules
// of GetRoster apply to the chain; an unknown revision number answers 404.
func (s *Service) GetRosterRevision(ctx context.Context, id string, revision *int) (contract.ResponseScheduleRoster, error) {
	if revision == nil {
		return s.GetRoster(ctx, id)
	}
	head, err := s.GetRoster(ctx, id)
	if err != nil {
		return contract.ResponseScheduleRoster{}, err
	}
	if head.RevisionNo == *revision {
		return head, nil
	}
	target, err := store.New(s.pool).RosterRevisionOfChain(ctx, store.RosterRevisionOfChainParams{
		LocationID: head.Location.Id, PeriodStart: pgDate(head.PeriodStart.Time), RevisionNo: int32(*revision), //nolint:gosec // a revision number is a small integer; an unknown one answers 404
	})
	if isNoRows(err) {
		return contract.ResponseScheduleRoster{}, notFoundRoster()
	}
	if err != nil {
		return contract.ResponseScheduleRoster{}, fmt.Errorf("read revision: %w", err)
	}
	return s.GetRoster(ctx, target)
}
