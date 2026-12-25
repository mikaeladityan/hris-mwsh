package overtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The read side of the routes (plan T61, docs/modules/overtime/api.md). The write side is in the other service files.
// Every read cuts the rows by the company access list of the Actor (BR15) and answers 404 for a row out of scope (AB7).

// defaultOwnLimit is the page size of the own list when the request sends none (api.md → List query).
const defaultOwnLimit = 30

func errOrderNotFound() error { return httpx.NotFound("Perintah lembur tidak ditemukan", "") }

// readSnapshot runs fn on one read-only snapshot of the database. A list reads its page and its total (a page past the end
// reads the total from the first page) in the same snapshot, so the two never disagree (tobo-r2-r2-s12-F2).
func (s *Service) readSnapshot(ctx context.Context, fn func(q *store.Queries) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("overtime: begin read snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(store.New(tx))
}

// ActorOf builds the Actor of a request user: the account, the employee of the account, and the company access list. All
// three are read here, never from the request (S05, S10). An account with no employee has an empty EmployeeID.
func (s *Service) ActorOf(ctx context.Context, user auth.User) (Actor, error) {
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Actor{}, fmt.Errorf("overtime: company scope: %w", err)
	}
	actor := Actor{AccountID: user.ID, Scope: scope, IsAdmin: user.IsSystem}
	emp, err := store.New(s.pool).EmployeeOfAccount(ctx, user.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return Actor{}, fmt.Errorf("overtime: employee of account: %w", err)
	default:
		actor.EmployeeID = emp.ID
	}
	return actor, nil
}

func companyIDs(scope rbac.Scope) []string {
	if scope.IDs == nil {
		return []string{}
	}
	return scope.IDs
}

// zonesOf reads the work zone of each (employee, date) pair in one query (D09).
func (s *Service) zonesOf(ctx context.Context, pairs []zonePair) (zoneIndex, error) {
	return zonesWith(ctx, store.New(s.pool), pairs)
}

// zonesWith is zonesOf on the queries of a caller: the queue detail reads inside the transaction of a decision.
func zonesWith(ctx context.Context, q *store.Queries, pairs []zonePair) (zoneIndex, error) {
	out := zoneIndex{}
	if len(pairs) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(pairs))
	dates := make([]pgtype.Date, 0, len(pairs))
	for _, p := range pairs {
		ids = append(ids, p.employeeID)
		dates = append(dates, pgDate(p.date))
	}
	rows, err := q.WorkZones(ctx, store.WorkZonesParams{EmployeeIds: ids, WorkDates: dates})
	if err != nil {
		return nil, fmt.Errorf("overtime: read work zones: %w", err)
	}
	for _, r := range rows {
		out.put(r.EmployeeID, r.WorkDate.Time, r.TimeZone.String)
	}
	return out, nil
}

type zonePair struct {
	employeeID string
	date       time.Time
}

// ── own orders ───────────────────────────────────────────────────────────────

// OwnOrderPage is one keyset page of the own list.
type OwnOrderPage struct {
	Items      []store.ListOwnOrdersRow
	Zones      zoneIndex
	NextCursor string
}

// ListOwnOrders lists the orders of the employee of the token (BR4, AB6). An account with no employee has none.
func (s *Service) ListOwnOrders(ctx context.Context, actor Actor, chip, cursor string, limit int) (OwnOrderPage, error) {
	if actor.EmployeeID == "" {
		return OwnOrderPage{Items: []store.ListOwnOrdersRow{}, Zones: zoneIndex{}}, nil
	}
	if limit < 1 {
		limit = defaultOwnLimit
	}
	if chip == "" {
		chip = "all"
	}
	pos, err := decodeOwnCursor(cursor)
	if err != nil {
		return OwnOrderPage{}, err
	}
	arg := store.ListOwnOrdersParams{EmployeeID: actor.EmployeeID, Chip: chip, Now: pgTime(s.now()), PageLimit: int32(limit + 1)}
	if pos.ID != "" {
		arg.AfterID, arg.AfterRank, arg.AfterStart = pgText(pos.ID), pgtype.Int4{Int32: pos.Rank, Valid: true}, pgTime(pos.Start)
	}
	rows, err := store.New(s.pool).ListOwnOrders(ctx, arg)
	if err != nil {
		return OwnOrderPage{}, fmt.Errorf("overtime: list own orders: %w", err)
	}
	page := OwnOrderPage{}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		page.NextCursor = encodeOwnCursor(ownCursor{Rank: last.SortRank, Start: last.WindowStart.Time, ID: last.ID})
	}
	page.Items = rows
	pairs := make([]zonePair, 0, len(rows))
	for _, r := range rows {
		pairs = append(pairs, zonePair{r.EmployeeID, r.WorkDate.Time})
	}
	if page.Zones, err = s.zonesOf(ctx, pairs); err != nil {
		return OwnOrderPage{}, err
	}
	return page, nil
}

// ReadOwnOrder reads one order of the employee of the token. Another employee and a missing order give one 404 (AB6).
func (s *Service) ReadOwnOrder(ctx context.Context, actor Actor, id string) (OrderView, error) {
	row, err := store.New(s.pool).GetOrderView(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (actor.EmployeeID == "" || row.EmployeeID != actor.EmployeeID)) {
		return OrderView{}, errOrderNotFound()
	}
	if err != nil {
		return OrderView{}, fmt.Errorf("overtime: read own order: %w", err)
	}
	return s.orderView(ctx, actor, OrderAccess{}, row)
}

// ── order list and detail ────────────────────────────────────────────────────

// OrderListQuery is the validated query of GET /orders. Empty values are filters that are off.
type OrderListQuery struct {
	Page, Take              int
	Search, Status, DayType string
	EmployeeID              string
	From, To                *time.Time
	SortBy, SortOrder       string
}

// OrderListPage is one page of the order list. Total counts the rows the caller may see (BR15).
type OrderListPage struct {
	Items []store.ListOrdersRow
	Zones zoneIndex
	Total int
}

// visibleParams builds the paths of ListOrders from the rights: the HR path from the read key, the tree path from the create
// key, and the step path from the queue keys. A path that the caller does not hold is switched off (BR15, AC28).
func (s *Service) visibleParams(actor Actor, access OrderAccess) store.ListOrdersParams {
	p := store.ListOrdersParams{
		TreeDate:           pgDate(dayOf(s.now())),
		HasHrPath:          access.Read,
		ScopeAll:           actor.Scope.All,
		CompanyIds:         companyIDs(actor.Scope),
		StepPermissionKeys: access.stepKeys(),
		SortBy:             "work_date", SortOrder: "desc",
	}
	if access.Create && actor.EmployeeID != "" {
		p.TreeManagerID = pgText(actor.EmployeeID)
	}
	if access.Approve && actor.EmployeeID != "" {
		p.StepEmployeeID = pgText(actor.EmployeeID)
	}
	return p
}

func dayOf(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ListVisibleOrders lists the orders that the rights of the caller reach, with the filters of the query.
func (s *Service) ListVisibleOrders(ctx context.Context, actor Actor, access OrderAccess, q OrderListQuery) (OrderListPage, error) {
	arg := s.visibleParams(actor, access)
	arg.Status, arg.EmployeeID, arg.DayType, arg.Search = optText(q.Status), optText(q.EmployeeID), optText(q.DayType), optText(q.Search)
	if q.From != nil {
		arg.FromDate = pgDate(*q.From)
	}
	if q.To != nil {
		arg.ToDate = pgDate(*q.To)
	}
	if q.SortBy != "" {
		arg.SortBy = q.SortBy
	}
	if q.SortOrder != "" {
		arg.SortOrder = q.SortOrder
	}
	arg.PageLimit, arg.PageOffset = pageWindow(q.Page, q.Take)
	var page OrderListPage
	// The total rides on each row. A page past the end has no row, so the first row of the list gives it (tobo-r1-s31-F2).
	// Both reads use one snapshot, so the items and the total agree (tobo-r2-r2-s12-F2).
	err := s.readSnapshot(ctx, func(q *store.Queries) error {
		rows, err := q.ListOrders(ctx, arg)
		if err != nil {
			return fmt.Errorf("overtime: list orders: %w", err)
		}
		page.Items = rows
		switch {
		case len(rows) > 0:
			page.Total = int(rows[0].Total)
		case arg.PageOffset > 0:
			count := arg
			count.PageLimit, count.PageOffset = 1, 0
			first, err := q.ListOrders(ctx, count)
			if err != nil {
				return fmt.Errorf("overtime: count orders: %w", err)
			}
			if len(first) > 0 {
				page.Total = int(first[0].Total)
			}
		}
		return nil
	})
	if err != nil {
		return OrderListPage{}, err
	}
	pairs := make([]zonePair, 0, len(page.Items))
	for _, r := range page.Items {
		pairs = append(pairs, zonePair{r.EmployeeID, r.WorkDate.Time})
	}
	if page.Zones, err = s.zonesOf(ctx, pairs); err != nil {
		return OrderListPage{}, err
	}
	return page, nil
}

func optText(s string) pgtype.Text { return pgText(s) }

// ReadOrder reads one order for the rights of the caller. An order outside every right and a missing order give one 404.
func (s *Service) ReadOrder(ctx context.Context, actor Actor, access OrderAccess, id string) (OrderView, error) {
	q := store.New(s.pool)
	row, err := q.GetOrderView(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return OrderView{}, errOrderNotFound()
	}
	if err != nil {
		return OrderView{}, fmt.Errorf("overtime: read order: %w", err)
	}
	// Visibility is the rule of the list, so the detail never shows an order that the list hides. The list predicate runs on
	// the requested id itself: a page cut cannot hide an order that the list shows (tobo-r1-s31-F1).
	arg := s.visibleParams(actor, access)
	arg.OrderID = pgText(id)
	arg.PageLimit = 1
	visible, err := q.ListOrders(ctx, arg)
	if err != nil {
		return OrderView{}, fmt.Errorf("overtime: check order access: %w", err)
	}
	if len(visible) == 0 {
		return OrderView{}, errOrderNotFound()
	}
	return s.orderView(ctx, actor, access, row)
}

// ReadWrittenOrder reads the order that the caller has just created or cancelled. The write path proved the access under the
// row lock, so this read skips the visibility check of the list (the tree of today can differ from the tree of the work date).
func (s *Service) ReadWrittenOrder(ctx context.Context, actor Actor, access OrderAccess, id string) (OrderView, error) {
	row, err := store.New(s.pool).GetOrderView(ctx, id)
	if err != nil {
		return OrderView{}, fmt.Errorf("overtime: read written order: %w", err)
	}
	return s.orderView(ctx, actor, access, row)
}

// OrderView is one order with what the detail needs. CanCancel and MyStepOrder are computed for the caller (S10).
type OrderView struct {
	Order       store.GetOrderViewRow
	Steps       []store.ListStepViewsRow
	TimeZone    string
	Realization *OrderRealizationView
	MyStepOrder *int
	CanCancel   bool
}

// OrderRealizationView is the realization of an order. Verified is nil before the first verification.
type OrderRealizationView struct {
	ID         string
	Proposed   int32
	RevisionNo int32
	Status     string
	Verified   *int32
}

func (s *Service) orderView(ctx context.Context, actor Actor, access OrderAccess, row store.GetOrderViewRow) (OrderView, error) {
	q := store.New(s.pool)
	steps, err := q.ListStepViews(ctx, []string{row.ID})
	if err != nil {
		return OrderView{}, fmt.Errorf("overtime: read steps: %w", err)
	}
	zones, err := s.zonesOf(ctx, []zonePair{{row.EmployeeID, row.WorkDate.Time}})
	if err != nil {
		return OrderView{}, err
	}
	view := OrderView{Order: row, Steps: steps, TimeZone: zones.of(row.EmployeeID, row.WorkDate.Time)}

	// One statement gives the status, the revision, and the minutes, so a verification that commits meanwhile cannot mix
	// the old status with the new revision (tobo-r1-s31-F3).
	rz, err := q.GetRealizationWithCurrent(ctx, row.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return OrderView{}, fmt.Errorf("overtime: read realization: %w", err)
	default:
		view.Realization = &OrderRealizationView{ID: rz.ID, Proposed: rz.ProposedMinutes, Status: rz.Status}
		if rz.CurrentRevisionNo > 0 {
			verified := rz.CurrentVerifiedMinutes
			view.Realization.RevisionNo, view.Realization.Verified = rz.CurrentRevisionNo, &verified
		}
	}

	order := store.OvertimeOrder{
		ID: row.ID, CreatedByAccountID: row.CreatedByAccountID, CreatedByEmployeeID: row.CreatedByEmployeeID,
		Status: row.Status, WindowStart: row.WindowStart, CurrentStepOrder: row.CurrentStepOrder,
	}
	view.CanCancel = CanCancel(order, actor.AccountID, access.Create, access.ActAs, s.now())
	view.MyStepOrder = s.myStep(actor, access, order, steps)
	return view, nil
}

// myStep is the PENDING step that waits for the caller. The creator never decides own order (SELF_DECISION), and a step
// after the window start no longer decides anything (AC27).
func (s *Service) myStep(actor Actor, access OrderAccess, order store.OvertimeOrder, steps []store.ListStepViewsRow) *int {
	if order.Status != statusPending || !order.CurrentStepOrder.Valid || !order.WindowStart.Time.After(s.now()) {
		return nil
	}
	if order.CreatedByAccountID == actor.AccountID || (actor.EmployeeID != "" && order.CreatedByEmployeeID == actor.EmployeeID) {
		return nil
	}
	for _, st := range steps {
		if st.StepOrder != order.CurrentStepOrder.Int32 || st.Status != "PENDING" {
			continue
		}
		if mayDecideStep(store.OvertimeOrderStep{
			StepOrder: st.StepOrder, ApproverKind: st.ApproverKind, ApproverEmployeeID: st.ApproverEmployeeID,
			PermissionKey: st.PermissionKey, Status: st.Status,
		}, actor.EmployeeID, access.stepKeys()) {
			n := int(st.StepOrder)
			return &n
		}
	}
	return nil
}

// ── employee lookup ──────────────────────────────────────────────────────────

// LookupEmployee is one direct report for the create panel.
type LookupEmployee struct {
	ID, Number, Name, TimeZone string
}

// LookupReports lists the direct reports of the caller on the work date, with the zone of their work location on that date.
// search is a case-insensitive part of the name or the number. take caps the answer (0 is no cap).
func (s *Service) LookupReports(ctx context.Context, actor Actor, workDate time.Time, search string, take int) ([]LookupEmployee, error) {
	if actor.EmployeeID == "" {
		return []LookupEmployee{}, nil
	}
	tree, err := placement.SubordinateTree(ctx, s.pool, actor.EmployeeID, workDate)
	if err != nil {
		return nil, fmt.Errorf("overtime: %w", err)
	}
	ids := make([]string, 0, len(tree))
	for _, sub := range tree {
		if sub.Depth == 1 {
			ids = append(ids, sub.EmployeeID)
		}
	}
	if len(ids) == 0 {
		return []LookupEmployee{}, nil
	}
	names, err := store.New(s.pool).EmployeeNames(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("overtime: read employee names: %w", err)
	}
	pairs := make([]zonePair, 0, len(names))
	for _, n := range names {
		pairs = append(pairs, zonePair{n.ID, workDate})
	}
	zones, err := s.zonesOf(ctx, pairs)
	if err != nil {
		return nil, err
	}
	out := make([]LookupEmployee, 0, len(names))
	needle := strings.ToLower(strings.TrimSpace(search))
	for _, n := range names {
		if needle != "" && !strings.Contains(strings.ToLower(n.FullName), needle) && !strings.Contains(strings.ToLower(n.EmployeeNumber), needle) {
			continue
		}
		out = append(out, LookupEmployee{ID: n.ID, Number: n.EmployeeNumber, Name: n.FullName, TimeZone: zones.of(n.ID, workDate)})
		if take > 0 && len(out) == take {
			break
		}
	}
	return out, nil
}

// ── realizations ─────────────────────────────────────────────────────────────

// RealizationListPage is one page of the HR list. Verified holds the newest verification of each row (BR14).
type RealizationListPage struct {
	Items    []store.ListRealizationsRow
	Verified map[string]store.OvertimeVerification
	Zones    zoneIndex
	Total    int
}

// ListRealizationRows lists the realizations of a tab. pending is PROPOSED, done is VERIFIED.
func (s *Service) ListRealizationRows(ctx context.Context, actor Actor, tab string, page, take int) (RealizationListPage, error) {
	status := "PROPOSED"
	if tab == "done" {
		status = "VERIFIED"
	}
	limit, offset := pageWindow(page, take)
	out := RealizationListPage{Verified: map[string]store.OvertimeVerification{}}
	// One snapshot for the page, the total, and the verifications (tobo-r2-r2-s12-F2).
	err := s.readSnapshot(ctx, func(q *store.Queries) error {
		rows, err := q.ListRealizations(ctx, store.ListRealizationsParams{
			Status: status, ScopeAll: actor.Scope.All, CompanyIds: companyIDs(actor.Scope), PageLimit: limit, PageOffset: offset,
		})
		if err != nil {
			return fmt.Errorf("overtime: list realizations: %w", err)
		}
		out.Items = rows
		if len(rows) == 0 && offset > 0 { // a page past the end: the first row gives the total (tobo-r1-s32-F2)
			first, err := q.ListRealizations(ctx, store.ListRealizationsParams{
				Status: status, ScopeAll: actor.Scope.All, CompanyIds: companyIDs(actor.Scope), PageLimit: 1,
			})
			if err != nil {
				return fmt.Errorf("overtime: count realizations: %w", err)
			}
			if len(first) > 0 {
				out.Total = int(first[0].Total)
			}
		}
		if len(rows) == 0 {
			return nil
		}
		out.Total = int(rows[0].Total)
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		cur, err := q.CurrentVerifications(ctx, ids)
		if err != nil {
			return fmt.Errorf("overtime: read verifications: %w", err)
		}
		for _, v := range cur {
			out.Verified[v.RealizationID] = v
		}
		return nil
	})
	if err != nil {
		return RealizationListPage{}, err
	}
	pairs := make([]zonePair, 0, len(out.Items))
	for _, r := range out.Items {
		pairs = append(pairs, zonePair{r.EmployeeID, r.WorkDate.Time})
	}
	if out.Zones, err = s.zonesOf(ctx, pairs); err != nil {
		return RealizationListPage{}, err
	}
	return out, nil
}

// RealizationView is one realization with its history, oldest first.
type RealizationView struct {
	Row           store.GetRealizationViewRow
	Verifications []store.ListVerificationViewsRow
	TimeZone      string
}

// upTo returns the view with the history cut at the revision. A replay of a command answers from the revision that the
// command made, even after a later correction (S11, AC26). The receiver stays as it was.
func (v RealizationView) upTo(revision int32) RealizationView {
	kept := make([]store.ListVerificationViewsRow, 0, len(v.Verifications))
	for _, h := range v.Verifications {
		if h.RevisionNo <= revision {
			kept = append(kept, h)
		}
	}
	v.Verifications = kept
	return v
}

// ReadRealization reads one realization inside the company access list. Out of scope and missing give one 404 (AB7).
func (s *Service) ReadRealization(ctx context.Context, actor Actor, id string) (RealizationView, error) {
	q := store.New(s.pool)
	row, err := q.GetRealizationView(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !actor.Scope.Allows(row.CompanyID)) {
		return RealizationView{}, httpx.NotFound("Realisasi lembur tidak ditemukan", "")
	}
	if err != nil {
		return RealizationView{}, fmt.Errorf("overtime: read realization: %w", err)
	}
	history, err := q.ListVerificationViews(ctx, id)
	if err != nil {
		return RealizationView{}, fmt.Errorf("overtime: read verification history: %w", err)
	}
	zones, err := s.zonesOf(ctx, []zonePair{{row.EmployeeID, row.WorkDate.Time}})
	if err != nil {
		return RealizationView{}, err
	}
	return RealizationView{Row: row, Verifications: history, TimeZone: zones.of(row.EmployeeID, row.WorkDate.Time)}, nil
}

// ── holiday work ─────────────────────────────────────────────────────────────

// HolidayWorkListPage is one page of the HR list. Ready is the answer of HolidayWorkReady for each row (BR11).
type HolidayWorkListPage struct {
	Items []store.ListHolidayWorkRow
	Ready map[string]bool
	Total int
}

// ListHolidayWorkRows lists the records of a tab. pending is PROPOSED, done is every decided record.
func (s *Service) ListHolidayWorkRows(ctx context.Context, actor Actor, tab string, page, take int) (HolidayWorkListPage, error) {
	if tab != "done" {
		tab = "pending"
	}
	limit, offset := pageWindow(page, take)
	out := HolidayWorkListPage{Ready: map[string]bool{}}
	// One snapshot for the page, the total, and the readiness (tobo-r2-r2-s12-F2).
	err := s.readSnapshot(ctx, func(q *store.Queries) error {
		rows, err := q.ListHolidayWork(ctx, store.ListHolidayWorkParams{
			Tab: tab, ScopeAll: actor.Scope.All, CompanyIds: companyIDs(actor.Scope), PageLimit: limit, PageOffset: offset,
		})
		if err != nil {
			return fmt.Errorf("overtime: list holiday work: %w", err)
		}
		out.Items = rows
		if len(rows) == 0 {
			if offset > 0 { // a page past the end: the first row gives the total (tobo-r1-s32-F2)
				first, err := q.ListHolidayWork(ctx, store.ListHolidayWorkParams{
					Tab: tab, ScopeAll: actor.Scope.All, CompanyIds: companyIDs(actor.Scope), PageLimit: 1,
				})
				if err != nil {
					return fmt.Errorf("overtime: count holiday work: %w", err)
				}
				if len(first) > 0 {
					out.Total = int(first[0].Total)
				}
			}
			return nil
		}
		out.Total = int(rows[0].Total)
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		ready, err := q.HolidayWorkReady(ctx, ids)
		if err != nil {
			return fmt.Errorf("overtime: read holiday work readiness: %w", err)
		}
		for _, r := range ready {
			out.Ready[r.HolidayWorkID] = r.Ready
		}
		return nil
	})
	if err != nil {
		return HolidayWorkListPage{}, err
	}
	return out, nil
}

// HolidayWorkView is one record with its employee and its readiness, for the answer of a decision.
type HolidayWorkView struct {
	Row   store.GetHolidayWorkViewRow
	Ready bool
}

// ReadHolidayWork reads one record inside the company access list. Out of scope and missing give one 404 (BR15).
func (s *Service) ReadHolidayWork(ctx context.Context, actor Actor, id string) (HolidayWorkView, error) {
	q := store.New(s.pool)
	row, err := q.GetHolidayWorkView(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !actor.Scope.Allows(row.CompanyID)) {
		return HolidayWorkView{}, httpx.NotFound("Catatan kerja hari libur tidak ditemukan", "")
	}
	if err != nil {
		return HolidayWorkView{}, fmt.Errorf("overtime: read holiday work: %w", err)
	}
	ready, err := q.HolidayWorkReady(ctx, []string{id})
	if err != nil {
		return HolidayWorkView{}, fmt.Errorf("overtime: read holiday work readiness: %w", err)
	}
	return HolidayWorkView{Row: row, Ready: len(ready) > 0 && ready[0].Ready}, nil
}
