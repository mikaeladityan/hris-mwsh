package attendance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

// visibility is who the caller may read (ADR 0035, S05, S09): everyone when the caller holds the all-companies key, else the
// companies of the access list, plus the employees in the manager chain of the caller. The Atasan has the chain and
// usually no list; HR has the list. Both are read fresh on each request.
type visibility struct {
	all       bool
	companies []string
	team      []string
	self      string // the employee id of the caller, "" when the account has none
}

func (s *service) visibilityOf(ctx context.Context, user auth.User) (visibility, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return visibility{}, err
	}
	v := visibility{all: scope.All, companies: companyIDs(scope), team: []string{}}
	q := store.New(s.pool)
	me, err := q.GetEmployeeOfAccount(ctx, pgtype.Text{String: user.ID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return visibility{}, fmt.Errorf("attendance: read the employee of the caller: %w", err)
	}
	v.self = me.ID
	team, err := q.ListTeamEmployeeIDs(ctx, store.ListTeamEmployeeIDsParams{ManagerID: me.ID, OnDate: dateArg(s.businessToday())})
	if err != nil {
		return visibility{}, fmt.Errorf("attendance: read the manager chain: %w", err)
	}
	if team != nil {
		v.team = team
	}
	return v, nil
}

// recordFilter is the validated query of the record list.
type recordFilter struct {
	month                            string
	employeeID, workMode, locationID string
	divisionID                       string
	sortBy, sortOrder                string
	page, take                       int
}

func (s *service) listRecords(ctx context.Context, user auth.User, f recordFilter) (contract.ResponseAttendanceRecordList, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceRecordList{}, err
	}
	month := f.month
	if month == "" {
		month = civil(s.now(), s.zone).Format("2006-01")
	}
	if !monthPattern.MatchString(month) {
		return contract.ResponseAttendanceRecordList{}, errValidation("month_format", "Bulan harus berformat YYYY-MM", "month")
	}
	from, err := time.Parse("2006-01", month)
	if err != nil {
		return contract.ResponseAttendanceRecordList{}, errValidation("month_format", "Bulan harus berformat YYYY-MM", "month")
	}
	q := store.New(s.pool)
	count, err := q.CountRecords(ctx, store.CountRecordsParams{
		HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, FromDate: dateArg(from), UntilDate: dateArg(from.AddDate(0, 1, 0)),
		EmployeeID: textOf(f.employeeID), WorkMode: textOf(f.workMode), LocationID: textOf(f.locationID), DivisionID: textOf(f.divisionID),
	})
	if err != nil {
		return contract.ResponseAttendanceRecordList{}, fmt.Errorf("attendance: count records: %w", err)
	}
	// BR28: above the cap the table does not show and the screen asks for a narrower filter.
	if count > historyCapRows {
		return contract.ResponseAttendanceRecordList{}, domainError(CodeFilterTooBroad, "Terlalu banyak data. Persempit filter")
	}
	sortBy, sortOrder := f.sortBy, f.sortOrder
	if sortBy == "" {
		sortBy = "work_date"
	}
	if sortOrder == "" {
		sortOrder = "desc"
	}
	skip, limit := pageOf(f.page, f.take)
	rows, err := q.ListRecords(ctx, store.ListRecordsParams{
		HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, FromDate: dateArg(from), UntilDate: dateArg(from.AddDate(0, 1, 0)),
		EmployeeID: textOf(f.employeeID), WorkMode: textOf(f.workMode), LocationID: textOf(f.locationID), DivisionID: textOf(f.divisionID),
		SortBy: sortBy, SortOrder: sortOrder, Skip: skip, Take: limit,
	})
	if err != nil {
		return contract.ResponseAttendanceRecordList{}, fmt.Errorf("attendance: list records: %w", err)
	}
	items := make([]contract.AttendanceRecordRow, len(rows))
	for i, r := range rows {
		zone := r.TimeZone
		anomalies := make([]contract.AttendanceAnomalyKind, len(r.Anomalies))
		for j, a := range r.Anomalies {
			anomalies[j] = contract.AttendanceAnomalyKind(a)
		}
		items[i] = contract.AttendanceRecordRow{
			Id: r.ID, EmployeeId: r.EmployeeID, EmployeeNumber: r.EmployeeNumber, EmployeeName: r.EmployeeName, WorkDate: openapiDate(r.WorkDate.Time),
			OccurrenceNo: int(r.OccurrenceNo), WorkMode: contract.ScheduleWorkMode(r.WorkMode), LocationId: r.LocationID, LocationName: r.LocationName,
			TimeZone: &zone, DailyStatus: contract.AttendanceDailyStatus(r.DailyStatus), EffectiveInAt: instantPtrOut(r.EffectiveInAt),
			EffectiveOutAt: instantPtrOut(r.EffectiveOutAt), LateMinutes: int(r.LateMinutes), EarlyLeaveMinutes: int(r.EarlyLeaveMinutes),
			BreakMinutes: int(r.BreakMinutes), Anomalies: anomalies,
		}
	}
	return contract.ResponseAttendanceRecordList{Items: items, Total: int(count), Page: pageNumber(f.page), Take: int(limit)}, nil
}

// recordInScope reads a record the caller may see. A missing id and an invisible id give the same 404 (AC62, BR27).
func (s *service) recordInScope(ctx context.Context, q *store.Queries, vis visibility, id string) (store.GetRecordInScopeRow, error) {
	rec, err := q.GetRecordInScope(ctx, store.GetRecordInScopeParams{ID: id, HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team})
	if errors.Is(err, pgx.ErrNoRows) {
		return rec, errRecordNotFound()
	}
	if err != nil {
		return rec, fmt.Errorf("attendance: read the record: %w", err)
	}
	return rec, nil
}

func (s *service) getRecord(ctx context.Context, user auth.User, id string) (contract.ResponseAttendanceRecordDetail, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	q := store.New(s.pool)
	rec, err := s.recordInScope(ctx, q, vis, id)
	if err != nil {
		return contract.ResponseAttendanceRecordDetail{}, err
	}
	out := contract.ResponseAttendanceRecordDetail{
		Id: rec.ID, EmployeeId: rec.EmployeeID, EmployeeNumber: rec.EmployeeNumber, EmployeeName: rec.EmployeeName, WorkDate: openapiDate(rec.WorkDate.Time),
		OccurrenceNo: int(rec.OccurrenceNo), WorkMode: contract.ScheduleWorkMode(rec.WorkMode), WfaAreaName: textPtrOut(rec.WfaAreaName),
		LocationId: rec.LocationID, LocationName: rec.LocationName, TimeZone: rec.TimeZone, PlannedStartAt: contract.AttendanceInstant(rec.PlannedStartAt.Time),
		PlannedEndAt: contract.AttendanceInstant(rec.PlannedEndAt.Time), DailyStatus: contract.AttendanceDailyStatus(rec.DailyStatus),
		CloseReason: textPtrOut(rec.CloseReason), EffectiveInAt: instantPtrOut(rec.EffectiveInAt), EffectiveOutAt: instantPtrOut(rec.EffectiveOutAt),
		LateMinutes: int(rec.LateMinutes), EarlyLeaveMinutes: int(rec.EarlyLeaveMinutes), BreakMinutes: int(rec.BreakMinutes), RowVersion: int(rec.RowVersion),
		OwnRecord: vis.self != "" && vis.self == rec.EmployeeID,
	}
	attempts, err := q.CountAttemptsOnDate(ctx, store.CountAttemptsOnDateParams{EmployeeID: rec.EmployeeID, TimeZone: rec.TimeZone, WorkDate: rec.WorkDate})
	if err != nil {
		return out, fmt.Errorf("attendance: count the attempts: %w", err)
	}
	out.RefusedAttempts = int(attempts)

	punches, err := q.ListPunchesOfRecord(ctx, rec.ID)
	if err != nil {
		return out, fmt.Errorf("attendance: list punches: %w", err)
	}
	out.Punches = make([]contract.AttendancePunchView, len(punches))
	for i, p := range punches {
		flags := make([]contract.AttendanceFlag, len(p.Flags))
		for j, f := range p.Flags {
			flags[j] = contract.AttendanceFlag(f)
		}
		view := contract.AttendancePunchView{
			Id: p.ID, Kind: contract.AttendancePunchKind(p.Kind), OriginalAt: contract.AttendanceInstant(p.ServerAt.Time),
			ZoneResult: contract.AttendanceZoneResult(p.ZoneResult), Flags: flags, Note: textPtrOut(p.Note), EvidenceAvailable: p.EvidenceAvailable,
		}
		if p.AccuracyM >= 0 {
			acc := p.AccuracyM
			view.AccuracyM = &acc
		}
		if p.DistanceM.Valid {
			d := int(p.DistanceM.Int32)
			view.DistanceM = &d
		}
		switch view.Kind { // BR21: the effective time is the record time, which a correction may have changed
		case contract.AttendancePunchKindCLOCKIN:
			view.EffectiveAt = instantPtrOut(rec.EffectiveInAt)
		case contract.AttendancePunchKindCLOCKOUT:
			view.EffectiveAt = instantPtrOut(rec.EffectiveOutAt)
		}
		out.Punches[i] = view
	}

	breaks, err := q.ListBreaksOfRecord(ctx, rec.ID)
	if err != nil {
		return out, fmt.Errorf("attendance: list breaks: %w", err)
	}
	out.Breaks = make([]contract.AttendanceBreakView, len(breaks))
	for i, b := range breaks {
		start := b.StartPunchID
		out.Breaks[i] = contract.AttendanceBreakView{
			Id: b.ID, StartPunchId: &start, EndPunchId: textPtrOut(b.EndPunchID), EffectiveStartAt: contract.AttendanceInstant(b.EffectiveStartAt.Time),
			EffectiveEndAt: instantPtrOut(b.EffectiveEndAt),
		}
	}

	corrections, err := q.ListCorrectionsOfRecord(ctx, rec.ID)
	if err != nil {
		return out, fmt.Errorf("attendance: list corrections: %w", err)
	}
	out.Corrections = make([]contract.AttendanceCorrectionView, len(corrections))
	for i, c := range corrections {
		view := contract.AttendanceCorrectionView{
			Id: c.ID, Target: contract.AttendanceCorrectionTarget(c.Target), BreakId: textPtrOut(c.BreakID), ValueBefore: instantPtrOut(c.ValueBefore),
			ValueAfter: instantPtrOut(c.ValueAfter), Reason: c.Reason, ActorAccountId: c.ActorAccountID, ActorName: textPtrOut(c.ActorName),
			Source: contract.AttendanceCorrectionSource(c.Source), RequestId: textPtrOut(c.RequestID), CreatedAt: contract.AttendanceInstant(c.CreatedAt.Time),
		}
		if c.RequestKind != "" {
			kind := contract.AttendanceRequestKind(c.RequestKind)
			view.RequestKind = &kind
		}
		out.Corrections[i] = view
	}

	anomalies, err := q.ListAnomaliesOfRecord(ctx, rec.ID)
	if err != nil {
		return out, fmt.Errorf("attendance: list anomalies: %w", err)
	}
	out.Anomalies = make([]contract.AttendanceAnomalyView, len(anomalies))
	for i, a := range anomalies {
		out.Anomalies[i] = contract.AttendanceAnomalyView{
			Id: a.ID, Kind: contract.AttendanceAnomalyKind(a.Kind), Since: contract.AttendanceInstant(a.Since.Time), ResolvedAt: instantPtrOut(a.ResolvedAt),
		}
	}
	return out, nil
}

// recordEvidence is the evidence opening of HR and the Atasan (BR27, BR47). The scope check comes first, so a foreign id is
// a 404 that writes nothing. The activity line is written before any URL is made: an opening that cannot be audited gives
// no URL. The URLs live 60 seconds.
func (s *service) recordEvidence(ctx context.Context, user auth.User, id string) (contract.ResponseAttendanceEvidence, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceEvidence{}, err
	}
	q := store.New(s.pool)
	rec, err := s.recordInScope(ctx, q, vis, id)
	if err != nil {
		return contract.ResponseAttendanceEvidence{}, err
	}
	rows, err := q.ListEvidenceOfRecord(ctx, rec.ID)
	if err != nil {
		return contract.ResponseAttendanceEvidence{}, fmt.Errorf("attendance: list the evidence: %w", err)
	}
	desc := fmt.Sprintf("Attendance evidence opened: record %s (employee %s)", rec.ID, rec.EmployeeID)
	if err := s.activity.LogTxCompanies(ctx, s.pool, []string{rec.CompanyID}, activity.Update, desc); err != nil {
		return contract.ResponseAttendanceEvidence{}, err
	}
	out := contract.ResponseAttendanceEvidence{Items: []contract.AttendanceEvidenceItem{}}
	for _, r := range rows {
		if r.EvidenceRemovedAt.Valid {
			out.Removed = true
		}
		if !r.SelfieKey.Valid {
			continue
		}
		url, err := s.storage.PresignGet(ctx, r.SelfieKey.String, evidenceURLLife)
		if err != nil {
			return out, fmt.Errorf("attendance: presign the selfie: %w", err)
		}
		out.Items = append(out.Items, contract.AttendanceEvidenceItem{
			PunchId: r.ID, Kind: contract.AttendancePunchKind(r.Kind), SelfieUrl: url, SelfieUrlExpiresAt: contract.AttendanceInstant(s.now().Add(evidenceURLLife)),
			Latitude: r.Latitude, Longitude: r.Longitude, PositionAt: contract.AttendanceInstant(r.PositionAt.Time),
		})
	}
	out.Removed = out.Removed && len(out.Items) == 0
	return out, nil
}

// anomalyFilter is the validated query of the anomaly queue.
type anomalyFilter struct {
	kind, divisionID string
	from, until      *time.Time
	page, take       int
}

func (s *service) listAnomalies(ctx context.Context, user auth.User, f anomalyFilter) (contract.ResponseAttendanceAnomalyList, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceAnomalyList{}, err
	}
	q := store.New(s.pool)
	var from, until pgtype.Date
	if f.from != nil {
		from = dateArg(*f.from)
	}
	if f.until != nil {
		until = dateArg(*f.until)
	}
	total, err := q.CountAnomalies(ctx, store.CountAnomaliesParams{
		HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, Kind: textOf(f.kind), FromDate: from, UntilDate: until, DivisionID: textOf(f.divisionID),
	})
	if err != nil {
		return contract.ResponseAttendanceAnomalyList{}, fmt.Errorf("attendance: count anomalies: %w", err)
	}
	skip, limit := pageOf(f.page, f.take)
	rows, err := q.ListAnomalies(ctx, store.ListAnomaliesParams{
		HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, Kind: textOf(f.kind), FromDate: from, UntilDate: until,
		DivisionID: textOf(f.divisionID), Skip: skip, Take: limit,
	})
	if err != nil {
		return contract.ResponseAttendanceAnomalyList{}, fmt.Errorf("attendance: list anomalies: %w", err)
	}
	cfg, err := s.loadSettings(ctx, s.pool, vis.self, s.businessToday())
	if err != nil {
		return contract.ResponseAttendanceAnomalyList{}, err
	}
	items := make([]contract.AttendanceAnomalyRow, len(rows))
	for i, r := range rows {
		zone := r.TimeZone
		items[i] = contract.AttendanceAnomalyRow{
			Id: r.ID, RecordId: r.RecordID, EmployeeId: r.EmployeeID, EmployeeNumber: r.EmployeeNumber, EmployeeName: r.EmployeeName,
			WorkDate: openapiDate(r.WorkDate.Time), TimeZone: &zone, Kind: contract.AttendanceAnomalyKind(r.Kind), RefusedAttempts: int(r.RefusedAttempts),
			Since: contract.AttendanceInstant(r.Since.Time),
		}
		var minutes int
		switch items[i].Kind {
		case contract.AttendanceAnomalyKindLATE:
			minutes = int(r.LateMinutes)
		case contract.AttendanceAnomalyKindEARLYLEAVE:
			minutes = int(r.EarlyLeaveMinutes)
		case contract.AttendanceAnomalyKindBREAKOVER:
			minutes = max(0, int(r.BreakMinutes)-allowanceOf(r.PlannedBreakMinutes, cfg.BreakFallback))
		default:
			continue
		}
		items[i].Minutes = &minutes
	}
	return contract.ResponseAttendanceAnomalyList{Items: items, Total: int(total), Page: pageNumber(f.page), Take: int(limit)}, nil
}

func (s *service) lookupEmployees(ctx context.Context, user auth.User, search string, take int) (contract.ResponseAttendanceEmployeeLookup, error) {
	vis, err := s.visibilityOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceEmployeeLookup{}, err
	}
	if take < 1 {
		take = lookupDefaultTake
	}
	if take > lookupMaxTake {
		take = lookupMaxTake
	}
	var pattern pgtype.Text
	if search != "" {
		pattern = pgtype.Text{String: "%" + db.SubstringPattern(search) + "%", Valid: true}
	}
	rows, err := store.New(s.pool).LookupEmployees(ctx, store.LookupEmployeesParams{
		HasAllCompanies: vis.all, CompanyIds: vis.companies, TeamIds: vis.team, Pattern: pattern, Take: int32(take), //nolint:gosec // at most 50
	})
	if err != nil {
		return contract.ResponseAttendanceEmployeeLookup{}, fmt.Errorf("attendance: lookup employees: %w", err)
	}
	out := contract.ResponseAttendanceEmployeeLookup{Items: make([]contract.AttendanceEmployeeOption, len(rows))}
	for i, r := range rows {
		out.Items[i] = contract.AttendanceEmployeeOption{Id: r.ID, EmployeeNumber: r.EmployeeNumber, Name: r.FullName}
	}
	return out, nil
}
