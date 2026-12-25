package overtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// The order service: preview and create (plan T55, docs/modules/overtime/flow.md §2). The lifecycle (accept, decline,
// cancel, decide) is plan T56 and has its own file.

// referenceAttempts is how many times a create draws a new reference after a clash of the unique key (D03).
const referenceAttempts = 5

// Planner reads the planned work of an employee over a date range. *plannedwork.Reader implements it.
type Planner interface {
	PlannedWindows(ctx context.Context, d plannedwork.DBTX, employeeID string, from, to time.Time) ([]plannedwork.Day, error)
}

// OrderNotifier tells the first approver that an order waits (BR17). It runs in the transaction of the create, so the
// notification and the order commit together (J02). A nil notifier writes no notification.
type OrderNotifier interface {
	OrderSubmitted(ctx context.Context, tx pgx.Tx, event OrderSubmittedEvent) error
}

// OrderSubmittedEvent is what the notifier needs. FirstStep is the step that decides now.
type OrderSubmittedEvent struct {
	Order     store.OvertimeOrder
	FirstStep store.OvertimeOrderStep
}

// ServiceConfig is what NewService needs. Notifier may be nil.
type ServiceConfig struct {
	Pool     *pgxpool.Pool
	Now      func() time.Time
	Settings *settings.Reader
	Planner  Planner
	Activity *activity.Writer
	Notifier OrderNotifier
	// Creditor writes the compensation leave of an approved holiday work record (BR13). A nil value takes the fail-closed
	// default, so an unwired creditor never reports a credit that does not exist.
	Creditor timeoffports.CompCreditor
}

// Service holds the order use cases of the module.
type Service struct {
	pool       *pgxpool.Pool
	now        func() time.Time
	settings   *settings.Reader
	planner    Planner
	placements placement.Source
	activity   *activity.Writer
	notifier   OrderNotifier
	creditor   timeoffports.CompCreditor
}

// NewService returns the service. A nil Now takes time.Now. A nil Creditor takes the unwired default.
func NewService(c ServiceConfig) *Service {
	now := c.Now
	if now == nil {
		now = time.Now
	}
	creditor := c.Creditor
	if creditor == nil {
		creditor = timeoffports.UnwiredCompCreditor{}
	}
	return &Service{pool: c.Pool, now: now, settings: c.Settings, planner: c.Planner, activity: c.Activity, notifier: c.Notifier, creditor: creditor}
}

// Actor is the caller of an order use case. The handler reads it from the token and never from the body (S05).
type Actor struct {
	AccountID  string
	EmployeeID string
	// Scope is the company access list of the caller (BR15, ADR 0035).
	Scope rbac.Scope
	// IsAdmin is true for a system position (Admin). Only the holiday work decision reads it: Admin may decide the own
	// record (AC17). The handler sets it from the token.
	IsAdmin bool
}

// OrderPreview is the answer of PreviewOrder. The used minutes are the totals with this window added. They are nil on a
// rest day or holiday, which have no cap (BR6).
type OrderPreview struct {
	WorkDate        time.Time
	DayType         string
	TimeZone        string
	WindowMinutes   int
	DayMinutesUsed  *int
	DayMinutesMax   *int
	WeekMinutesUsed *int
	WeekMinutesMax  *int
}

// CreatedOrder is the answer of CreateOrder. Replay is true when the key had created the order before (S11).
type CreatedOrder struct {
	Order    store.OvertimeOrder
	Steps    []store.OvertimeOrderStep
	TimeZone string
	Replay   bool
}

// orderPlan is the result of the checks that need no lock: everything the server derives, and the cap values.
type orderPlan struct {
	req      orderRequest
	workDate time.Time
	zone     *time.Location
	zoneName string
	place    settings.Placement
	dayType  string
	minutes  int
	maxDay   int
	maxWeek  int
	subject  settings.Subject
}

// PreviewOrder runs the same checks as CreateOrder and writes nothing (flow §2). It also reports an overlap with a live
// order, which the create call leaves to the exclusion constraint.
func (s *Service) PreviewOrder(ctx context.Context, actor Actor, req orderRequest) (OrderPreview, error) {
	plan, err := s.plan(ctx, s.pool, actor, req)
	if err != nil {
		return OrderPreview{}, err
	}
	q := store.New(s.pool)
	overlaps, err := q.HasOverlappingOrder(ctx, store.HasOverlappingOrderParams{
		EmployeeID: req.EmployeeID, WindowStart: pgTime(req.WindowStart), WindowEnd: pgTime(req.WindowEnd),
	})
	if err != nil {
		return OrderPreview{}, fmt.Errorf("overtime: check overlap: %w", err)
	}
	if overlaps {
		return OrderPreview{}, errOverlap()
	}
	dayUsed, weekUsed, err := s.checkCapsOf(ctx, q, plan)
	if err != nil {
		return OrderPreview{}, err
	}
	out := OrderPreview{WorkDate: plan.workDate, DayType: plan.dayType, TimeZone: plan.zoneName, WindowMinutes: plan.minutes}
	if plan.dayType == DayTypeWorkday {
		dayTotal, weekTotal := dayUsed+plan.minutes, weekUsed+plan.minutes
		out.DayMinutesUsed, out.DayMinutesMax = &dayTotal, &plan.maxDay
		out.WeekMinutesUsed, out.WeekMinutesMax = &weekTotal, &plan.maxWeek
	}
	return out, nil
}

// CreateOrder creates an order for a direct report of the actor. The checks run in the order of flow §2 rule 1: the key,
// the work date, the direct report, the past date, the eligibility, the day type, the schedule overlap, then, under the
// employee lock, the caps and the insert. The workflow steps, the activity line, and the notification commit with the order.
//
// The same key and body replay the first order. The same key with another body answers 409 IDEMPOTENCY_CONFLICT (S11).
func (s *Service) CreateOrder(ctx context.Context, actor Actor, key string, req orderRequest) (CreatedOrder, error) {
	if key == "" {
		return CreatedOrder{}, fieldIssue("idempotency_key", "Kunci permintaan wajib diisi")
	}
	req.Reason = trimReason(req.Reason)
	if err := validateReason(req.Reason); err != nil {
		return CreatedOrder{}, err
	}
	hash := req.hash()
	if first, found, err := s.replay(ctx, s.pool, actor, key, hash); err != nil || found {
		return first, err
	}

	plan, err := s.plan(ctx, s.pool, actor, req)
	if err != nil {
		return CreatedOrder{}, err
	}
	if err := validateCompensation(plan.dayType, req.Compensation); err != nil {
		return CreatedOrder{}, err
	}

	var out CreatedOrder
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// One lock per employee covers the sums and the insert, so two parallel creates cannot both pass (D12, AC21).
		if err := q.LockEmployeeOrders(ctx, req.EmployeeID); err != nil {
			return fmt.Errorf("overtime: lock employee orders: %w", err)
		}
		// A parallel create with the same key finished while this one waited for the lock: replay it.
		if first, found, err := s.replay(ctx, tx, actor, key, hash); err != nil || found {
			out = first
			return err
		}
		if _, _, err := s.checkCapsOf(ctx, q, plan); err != nil {
			return err
		}
		flow, err := s.planSteps(ctx, tx, actor, plan)
		if err != nil {
			return err
		}
		out, err = s.insertOrder(ctx, tx, actor, key, hash, plan, flow)
		return err
	})
	if errors.Is(err, ErrCreateKeyTaken) {
		// The same key came in for another employee in parallel. The first one won: answer its replay or the conflict.
		first, found, rerr := s.replay(ctx, s.pool, actor, key, hash)
		if rerr != nil {
			return CreatedOrder{}, rerr
		}
		if found {
			return first, nil
		}
	}
	return out, err
}

// replay reads the order that the key created. found is false when the key is new. Another body gives 409 (S11).
// An order outside the company list of the actor is a 404, before the hash and the steps are read (BR15, S05): a replay
// after the access was revoked must not return the order.
func (s *Service) replay(ctx context.Context, d dbstore.DBTX, actor Actor, key, hash string) (CreatedOrder, bool, error) {
	q := store.New(d)
	order, err := q.GetOrderByCreateKey(ctx, store.GetOrderByCreateKeyParams{CreatedByAccountID: actor.AccountID, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return CreatedOrder{}, false, nil
	}
	if err != nil {
		return CreatedOrder{}, false, fmt.Errorf("overtime: read create key: %w", err)
	}
	if !actor.Scope.Allows(order.CompanyID) {
		return CreatedOrder{}, false, httpx.NotFound("Karyawan tidak ditemukan", "")
	}
	if order.RequestHash != hash {
		return CreatedOrder{}, false, httpx.Conflict("Kunci permintaan sudah dipakai untuk isi yang berbeda", CodeIdempotencyConflict, nil)
	}
	steps, err := q.ListOrderSteps(ctx, order.ID)
	if err != nil {
		return CreatedOrder{}, false, fmt.Errorf("overtime: read steps: %w", err)
	}
	zoneName, err := s.zoneNameOf(ctx, d, order.EmployeeID, order.WorkDate.Time)
	if err != nil {
		return CreatedOrder{}, false, err
	}
	return CreatedOrder{Order: order, Steps: steps, TimeZone: zoneName, Replay: true}, true, nil
}

// zoneNameOf reads the zone of the work location of the employee on the date.
func (s *Service) zoneNameOf(ctx context.Context, d dbstore.DBTX, employeeID string, date time.Time) (string, error) {
	place, found, err := s.placements.EffectivePlacement(ctx, d, employeeID, date)
	if err != nil {
		return "", fmt.Errorf("overtime: %w", err)
	}
	if !found {
		return "UTC", nil
	}
	_, name, err := s.zoneOfLocation(ctx, d, place.LocationID)
	return name, err
}

// zoneOfLocation loads the zone of a location. An employee with no location on the date reads in UTC.
func (s *Service) zoneOfLocation(ctx context.Context, d dbstore.DBTX, locationID string) (*time.Location, string, error) {
	if locationID == "" {
		return time.UTC, "UTC", nil
	}
	name, err := store.New(d).LocationTimeZone(ctx, locationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.UTC, "UTC", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("overtime: read location zone: %w", err)
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, "", fmt.Errorf("overtime: location zone %q: %w", name, err)
	}
	return zone, name, nil
}

// plan runs the checks that need no lock, in the order of flow §2 rule 1, and returns what the server derives.
func (s *Service) plan(ctx context.Context, d dbstore.DBTX, actor Actor, req orderRequest) (orderPlan, error) {
	if err := validateWindow(req.WindowStart, req.WindowEnd); err != nil {
		return orderPlan{}, err
	}
	place, zone, zoneName, workDate, err := s.workDateOf(ctx, d, actor, req)
	if err != nil {
		return orderPlan{}, err
	}
	// An employee outside the company list of the caller is a 404, like a missing one (BR15, S05). The check runs before
	// the client date check, so a wrong date never shows whether an out-of-scope employee exists.
	if !actor.Scope.Allows(place.CompanyID) {
		return orderPlan{}, httpx.NotFound("Karyawan tidak ditemukan", "")
	}
	if req.ClientWorkDate != nil && !sameDate(*req.ClientWorkDate, workDate) {
		return orderPlan{}, ruleError(CodeWorkDateMismatch, "Tanggal kerja tidak sama dengan tanggal lokal waktu mulai")
	}
	direct, err := placement.IsDirectReport(ctx, d, actor.EmployeeID, req.EmployeeID, workDate)
	if err != nil {
		return orderPlan{}, err
	}
	if !direct {
		return orderPlan{}, httpx.Forbidden("Karyawan bukan bawahan langsung pada tanggal kerja", CodeNotDirectReport)
	}
	if workDate.Before(localDate(s.now(), zone)) {
		return orderPlan{}, ruleError(CodePastDate, "Perintah lembur tidak boleh untuk tanggal yang sudah lewat")
	}

	subject, err := settings.SubjectOf(ctx, d, s.placements, req.EmployeeID, workDate)
	if err != nil {
		return orderPlan{}, err
	}
	eligible, err := s.readBool(ctx, d, KeyEligible, subject, workDate)
	if err != nil {
		return orderPlan{}, err
	}
	if !eligible {
		return orderPlan{}, ruleError(CodeNotEligible, "Karyawan tidak berhak atas perintah lembur")
	}

	from, to := touchedRange(req.WindowStart, req.WindowEnd, zone)
	days, err := s.planner.PlannedWindows(ctx, d, req.EmployeeID, from, to)
	if errors.Is(err, plannedwork.ErrEmployeeNotFound) {
		return orderPlan{}, httpx.NotFound("Karyawan tidak ditemukan", "")
	}
	if err != nil {
		return orderPlan{}, fmt.Errorf("overtime: planned windows: %w", err)
	}
	dayType := DayTypeWorkday
	for _, day := range days {
		if sameDate(day.Date, workDate) {
			dayType = dayTypeOf(day)
		}
	}
	// The check runs for any day type: overtime is time outside the schedule (BR1, AC29).
	if overlapsPlannedWindow(days, req.WindowStart, req.WindowEnd) {
		return orderPlan{}, ruleError(CodeInsideSchedule, "Jendela lembur bertabrakan dengan jam kerja terjadwal")
	}

	maxDay, err := s.readInt(ctx, d, KeyMaxMinutesPerDay, subject, workDate)
	if err != nil {
		return orderPlan{}, err
	}
	maxWeek, err := s.readInt(ctx, d, KeyMaxMinutesPerWeek, subject, workDate)
	if err != nil {
		return orderPlan{}, err
	}
	return orderPlan{
		req: req, workDate: workDate, zone: zone, zoneName: zoneName, place: place, dayType: dayType,
		minutes: int(req.WindowEnd.Sub(req.WindowStart) / time.Minute), maxDay: maxDay, maxWeek: maxWeek, subject: subject,
	}, nil
}

// workDateOf derives the work date: the local date of the window start in the zone of the work location (data rule 1a).
// The placement of the date decides the location, and the date decides the placement. A local date is at most one day
// from the UTC date, so the read tries the UTC date and its two neighbors. It accepts a candidate only when the zone of the
// placement of that candidate gives that same date. An employee with no placement on any candidate is a 404; a start whose
// candidates disagree (a zone change around midnight) is a 422.
//
// Every candidate is read before one is chosen (tobo-r2-r2-s6-F2):
//   - A start that no placement covers on its local date is a 404, also when a neighbor date has a placement of another zone
//     (the first day of a placement, tobo-r2-r2-s6-F1).
//   - Two candidates that both hold (a move between zones around midnight) are ambiguous. The client date picks one of them;
//     without it the answer is WORK_DATE_MISMATCH.
//   - Candidates with a placement that disagree with each other are WORK_DATE_MISMATCH too.
//
// The company access list is applied before a 422, so the answer never shows whether an out-of-scope employee exists (S05).
func (s *Service) workDateOf(ctx context.Context, d dbstore.DBTX, actor Actor, req orderRequest) (settings.Placement, *time.Location, string, time.Time, error) {
	type probe struct {
		place settings.Placement
		zone  *time.Location
		name  string
		local time.Time
	}
	fail := func(err error) (settings.Placement, *time.Location, string, time.Time, error) {
		return settings.Placement{}, nil, "", time.Time{}, err
	}
	utc := localDate(req.WindowStart, time.UTC)
	probes := map[string]probe{}
	var order []string // the candidate dates that have a placement, in the order that they were read
	for _, date := range []time.Time{utc, utc.AddDate(0, 0, 1), utc.AddDate(0, 0, -1)} {
		place, found, err := s.placements.EffectivePlacement(ctx, d, req.EmployeeID, date)
		if err != nil {
			return fail(fmt.Errorf("overtime: %w", err))
		}
		if !found {
			continue
		}
		zone, name, err := s.zoneOfLocation(ctx, d, place.LocationID)
		if err != nil {
			return fail(err)
		}
		key := date.Format(time.DateOnly)
		probes[key] = probe{place: place, zone: zone, name: name, local: localDate(req.WindowStart, zone)}
		order = append(order, key)
	}
	// EffectivePlacement answers for every employee that exists, with an empty location on a date that no assignment covers.
	// Such a candidate reads in UTC. It counts only when no candidate has a location: a candidate with a location is the
	// placement, and a date before it is not covered (the first day of a placement).
	located := false
	for _, key := range order {
		located = located || probes[key].place.LocationID != ""
	}
	// The three candidates may all lie before the first placement (a start two days before it). Then none has a location, yet
	// the date is still not covered. A placement that starts later makes the employee a located one (tobo-r3-r3-s1-F1).
	// A candidate that an assignment with no location covers stays: it reads in UTC. Only a candidate that no assignment covers
	// is dropped (tobo-r4-r4-s0-F1).
	if !located {
		q := store.New(d)
		later, err := q.HasLaterLocatedPlacement(ctx, store.HasLaterLocatedPlacementParams{
			EmployeeID: req.EmployeeID, AfterDate: pgDate(utc.AddDate(0, 0, 1)),
		})
		if err != nil {
			return fail(fmt.Errorf("overtime: read later placement: %w", err))
		}
		if later {
			kept := order[:0]
			for _, key := range order {
				date, _ := time.Parse(time.DateOnly, key)
				covered, err := q.HasAssignmentOn(ctx, store.HasAssignmentOnParams{EmployeeID: req.EmployeeID, OnDate: pgDate(date)})
				if err != nil {
					return fail(fmt.Errorf("overtime: read assignment cover: %w", err))
				}
				if covered {
					kept = append(kept, key)
				} else {
					delete(probes, key)
				}
			}
			order = kept
		}
	}
	var holds []probe // the candidates whose zone gives the candidate date itself, in scope
	inconsistent := false
	inScope := false
	for _, key := range order {
		p := probes[key]
		if !actor.Scope.Allows(p.place.CompanyID) || (located && p.place.LocationID == "") {
			continue
		}
		inScope = true
		if p.local.Format(time.DateOnly) == key {
			holds = append(holds, p)
		} else if o, ok := probes[p.local.Format(time.DateOnly)]; ok && (!located || o.place.LocationID != "") {
			inconsistent = true
		}
	}
	notFound := httpx.NotFound("Karyawan tidak ditemukan", "")
	mismatch := ruleError(CodeWorkDateMismatch, "Tanggal kerja tidak dapat ditentukan dari penempatan karyawan")
	switch {
	case !inScope:
		return fail(notFound)
	case len(holds) == 1:
		p := holds[0]
		return p.place, p.zone, p.name, p.local, nil
	case len(holds) > 1:
		if req.ClientWorkDate != nil {
			for _, p := range holds {
				if sameDate(*req.ClientWorkDate, p.local) {
					return p.place, p.zone, p.name, p.local, nil
				}
			}
		}
		return fail(mismatch)
	case inconsistent:
		return fail(mismatch)
	default:
		return fail(notFound)
	}
}

// checkCapsOf reads the used minutes of the live WORKDAY orders and applies BR5. The create call runs it under the lock.
// A rest-day order reads nothing: it has no cap (BR6).
func (s *Service) checkCapsOf(ctx context.Context, q *store.Queries, plan orderPlan) (dayUsed, weekUsed int, err error) {
	if plan.dayType != DayTypeWorkday {
		return 0, 0, nil
	}
	weekFrom, weekTo := weekRange(plan.workDate)
	row, err := q.DayWeekMinutes(ctx, store.DayWeekMinutesParams{
		EmployeeID: plan.req.EmployeeID, WorkDate: pgDate(plan.workDate), WeekFrom: pgDate(weekFrom), WeekTo: pgDate(weekTo),
	})
	if err != nil {
		return 0, 0, fmt.Errorf("overtime: read used minutes: %w", err)
	}
	dayUsed, weekUsed = int(row.DayMinutes), int(row.WeekMinutes)
	return dayUsed, weekUsed, checkCaps(plan.dayType, plan.minutes, dayUsed, weekUsed, plan.maxDay, plan.maxWeek)
}

// planSteps turns the effective workflow into step instances (BR2). The subject of the ATASAN reading is the creator, not
// the employee of the order (S05, top1-s0-F1): the first approver is the Atasan of the Atasan.
func (s *Service) planSteps(ctx context.Context, tx pgx.Tx, actor Actor, plan orderPlan) (plannedFlow, error) {
	process := ProcessOrder
	if plan.dayType != DayTypeWorkday {
		process = ProcessOrderRestDay
	}
	companyID := plan.place.CompanyID
	workflow, err := approval.EffectiveWorkflow(ctx, tx, process, &companyID, plan.workDate)
	if errors.Is(err, approval.ErrNoWorkflow) {
		return plannedFlow{}, ruleError(CodeNoApprovalFlow, "Alur persetujuan perintah lembur belum diatur untuk perusahaan ini")
	}
	if err != nil {
		return plannedFlow{}, err
	}
	planned, err := approval.PlanSteps(ctx, approval.PlacementManagers(tx), approval.PlanInput{
		Workflow: workflow, SubjectEmployeeID: actor.EmployeeID, OnDate: plan.workDate, HRStepKey: approval.HRStepOvertime,
	})
	if err != nil {
		return plannedFlow{}, fmt.Errorf("overtime: plan steps: %w", err)
	}
	return plannedFlow{versionID: workflow.VersionID, steps: planned}, nil
}

// plannedFlow is the workflow version of an order and the step instances that it gives.
type plannedFlow struct {
	versionID string
	steps     []approval.PlannedStep
}

// insertOrder writes the order, its steps, the activity line, and the notification in the caller's transaction.
func (s *Service) insertOrder(ctx context.Context, tx pgx.Tx, actor Actor, key, hash string, plan orderPlan, flow plannedFlow) (CreatedOrder, error) {
	now := s.now()
	q := store.New(tx)
	steps := flow.steps
	// The first WAITING step decides now. PlanSteps always leaves at least one (the HR step is the floor).
	current := 0
	for _, st := range steps {
		if st.Status == approval.StepWaiting {
			current = st.Order
			break
		}
	}
	workflowVersion := flow.versionID

	var order store.OvertimeOrder
	for attempt := 0; ; attempt++ {
		reference, err := newOrderReference()
		if err != nil {
			return CreatedOrder{}, err
		}
		order, err = s.insertOrderRow(ctx, tx, store.InsertOrderParams{
			Reference: reference, EmployeeID: plan.req.EmployeeID, CompanyID: plan.place.CompanyID,
			CreatedByEmployeeID: actor.EmployeeID, CreatedByAccountID: actor.AccountID, WorkDate: pgDate(plan.workDate),
			WindowStart: pgTime(plan.req.WindowStart), WindowEnd: pgTime(plan.req.WindowEnd), DayType: plan.dayType,
			Compensation: plan.req.Compensation, Reason: plan.req.Reason, CurrentStepOrder: int32(current),
			WorkflowVersionID: workflowVersion, IdempotencyKey: key, RequestHash: hash, Now: pgTime(now),
		})
		if errors.Is(err, ErrReferenceTaken) && attempt+1 < referenceAttempts {
			continue
		}
		if err != nil {
			return CreatedOrder{}, err
		}
		break
	}

	// One statement writes every step (D09). The rows come back in no fixed order, so sort them by the step order.
	rows, err := q.InsertOrderSteps(ctx, batchStepParams(order.ID, steps, current, now))
	if err != nil {
		return CreatedOrder{}, fmt.Errorf("overtime: insert steps: %w", err)
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a].StepOrder < rows[b].StepOrder })
	var first store.OvertimeOrderStep
	for _, row := range rows {
		if int(row.StepOrder) == current {
			first = row
		}
	}

	if err := s.activity.LogTxCompanies(ctx, tx, []string{order.CompanyID}, activity.Create,
		fmt.Sprintf("Membuat perintah lembur %s untuk tanggal %s", order.Reference, plan.workDate.Format(time.DateOnly))); err != nil {
		return CreatedOrder{}, err
	}
	if s.notifier != nil {
		if err := s.notifier.OrderSubmitted(ctx, tx, OrderSubmittedEvent{Order: order, FirstStep: first}); err != nil {
			return CreatedOrder{}, err
		}
	}
	return CreatedOrder{Order: order, Steps: rows, TimeZone: plan.zoneName}, nil
}

// insertOrderRow runs InsertOrder behind a savepoint, so a clash of the reference does not abort the transaction of the
// create (a refused statement aborts it). It maps the constraint errors (E03).
func (s *Service) insertOrderRow(ctx context.Context, tx pgx.Tx, arg store.InsertOrderParams) (store.OvertimeOrder, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return store.OvertimeOrder{}, fmt.Errorf("overtime: savepoint: %w", err)
	}
	order, err := store.New(sp).InsertOrder(ctx, arg)
	if err != nil {
		_ = sp.Rollback(ctx)
		return store.OvertimeOrder{}, mapOrderWriteError(err)
	}
	if err := sp.Commit(ctx); err != nil {
		return store.OvertimeOrder{}, fmt.Errorf("overtime: release savepoint: %w", err)
	}
	return order, nil
}

// stepParams builds the row of one planned step. The step that decides now is PENDING with its due time. A later step is
// WAITING. A skipped step carries the time of the skip and no account (overtime_order_steps_status_columns_check).
func stepParams(orderID string, st approval.PlannedStep, current bool, now time.Time) store.InsertOrderStepParams {
	p := store.InsertOrderStepParams{
		OrderID: orderID, StepOrder: int32(st.Order), //nolint:gosec // 1 to 10 (workflow_steps_step_order_check)
		ApproverKind: string(st.ApproverKind), Status: string(st.Status), Now: pgTime(now),
	}
	if st.ApproverKind == approval.KindAtasan {
		p.ApproverEmployeeID = pgText(st.ApproverEmployeeID)
	} else {
		p.PermissionKey = pgText(st.ApproverPermission)
	}
	switch {
	case st.Status == approval.StepSkipped:
		p.DecidedAt = pgTime(now)
	case current:
		p.Status = "PENDING"
		p.ActivatedAt, p.DueAt = pgTime(now), pgTime(dueAt(now, st.TimeLimitHours))
	}
	return p
}

// batchStepParams builds the arrays of InsertOrderSteps from the rows of stepParams, so both forms give the same row. An
// absent text is "" and an absent time is an invalid value: the query turns both into NULL.
func batchStepParams(orderID string, steps []approval.PlannedStep, current int, now time.Time) store.InsertOrderStepsParams {
	out := store.InsertOrderStepsParams{OrderID: orderID, Now: pgTime(now)}
	for _, st := range steps {
		p := stepParams(orderID, st, st.Order == current, now)
		out.StepOrders = append(out.StepOrders, p.StepOrder)
		out.ApproverKinds = append(out.ApproverKinds, p.ApproverKind)
		out.ApproverEmployeeIds = append(out.ApproverEmployeeIds, p.ApproverEmployeeID.String)
		out.PermissionKeys = append(out.PermissionKeys, p.PermissionKey.String)
		out.Statuses = append(out.Statuses, p.Status)
		out.DueAts = append(out.DueAts, p.DueAt)
		out.ActivatedAts = append(out.ActivatedAts, p.ActivatedAt)
		out.DecidedAts = append(out.DecidedAts, p.DecidedAt)
	}
	return out
}

// readInt and readBool read a Settings value for the employee on the date. A missing value is an error: the code holds none (D01).
func (s *Service) readInt(ctx context.Context, d dbstore.DBTX, key settings.Key, subject settings.Subject, date time.Time) (int, error) {
	got, err := s.settings.Resolve(ctx, d, key, subject, date)
	if err != nil {
		return 0, fmt.Errorf("overtime: setting %s: %w", key, err)
	}
	var v int
	if err := json.Unmarshal(got.Value, &v); err != nil {
		return 0, fmt.Errorf("overtime: setting %s is not an integer: %w", key, err)
	}
	return v, nil
}

// readBool reads overtime.eligible. A missing value answers false: an employee with no rule is not eligible (fail closed).
func (s *Service) readBool(ctx context.Context, d dbstore.DBTX, key settings.Key, subject settings.Subject, date time.Time) (bool, error) {
	got, err := s.settings.Resolve(ctx, d, key, subject, date)
	if errors.Is(err, settings.ErrNoValue) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("overtime: setting %s: %w", key, err)
	}
	var v bool
	if err := json.Unmarshal(got.Value, &v); err != nil {
		return false, fmt.Errorf("overtime: setting %s is not a boolean: %w", key, err)
	}
	return v, nil
}

func sameDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func pgTime(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func pgText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }
