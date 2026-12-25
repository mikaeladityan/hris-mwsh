package leave

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// The balance reads and the adjustment endpoint (T39). This file holds the reads. The adjustment is in
// service_balance_adjust.go. A service function returns the contract type of its route.

const (
	defaultLedgerLimit = 30
	defaultPageSize    = 25
	defaultLookupTake  = 20
	maxLookupTake      = 50
)

// Balances serves the balance and ledger routes. It owns no rule of the ledger: Adjust is the one write and it calls
// the Ledger.
type Balances struct {
	pool     *pgxpool.Pool
	ledger   *Ledger
	activity *activity.Writer
	now      func() time.Time
	loc      *time.Location
}

// NewBalances returns the balance service. A nil clock reads the system time, a nil location is UTC, and a nil log
// uses the default logger.
func NewBalances(pool *pgxpool.Pool, ledger *Ledger, log *slog.Logger, now func() time.Time, loc *time.Location) *Balances {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.UTC
	}
	return &Balances{pool: pool, ledger: ledger, activity: activity.New(pool, log), now: now, loc: loc}
}

func (b *Balances) businessDate() time.Time {
	y, m, d := b.now().In(b.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func employeeNotFound() *httpx.AppError {
	return httpx.NotFound("Karyawan tidak ditemukan", "EMPLOYEE_NOT_FOUND")
}

// scopeOf is the company scope of the request user, read fresh on each call (ADR 0035 §4, S05).
func (b *Balances) scopeOf(ctx context.Context, user auth.User) (rbac.Scope, error) {
	return rbac.CompanyScope(ctx, b.pool, user)
}

// readOnlyRepeatable is the one transaction shape of a read that runs several statements: every statement sees one
// snapshot, so the scope check and the data come from the same moment (S05, AC26).
var readOnlyRepeatable = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

func (b *Balances) readTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := b.pool.BeginTx(ctx, readOnlyRepeatable)
	if err != nil {
		return fmt.Errorf("leave: begin the read: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	return fn(tx)
}

func scopeIDs(scope rbac.Scope) []string {
	if scope.IDs == nil {
		return []string{}
	}
	return scope.IDs
}

// employeeInScope reads one employee for an HR route. A missing employee and an employee outside the company access
// list give the same 404, so the answer never confirms that an id exists (S05). The scope and the employee row are read
// through tx, so the company that decides the answer is the company of the same snapshot as the later reads. lock takes
// a share lock on the employee row for a write, so the company cannot change before the write commits.
func (b *Balances) employeeInScope(ctx context.Context, tx store.DBTX, user auth.User, employeeID string, lock bool) (store.GetEmployeeForBalanceRow, error) {
	scope, err := rbac.CompanyScope(ctx, tx, user)
	if err != nil {
		return store.GetEmployeeForBalanceRow{}, err
	}
	q := store.New(tx)
	var row store.GetEmployeeForBalanceRow
	if lock {
		var locked store.GetEmployeeForBalanceShareRow
		locked, err = q.GetEmployeeForBalanceShare(ctx, employeeID)
		row = store.GetEmployeeForBalanceRow(locked)
	} else {
		row, err = q.GetEmployeeForBalance(ctx, employeeID)
	}
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !scope.Allows(row.CompanyID)) {
		return store.GetEmployeeForBalanceRow{}, employeeNotFound()
	}
	if err != nil {
		return store.GetEmployeeForBalanceRow{}, fmt.Errorf("leave: get the employee: %w", err)
	}
	return row, nil
}

func leaveDate(d pgtype.Date) contract.LeaveDate { return openapi_types.Date{Time: d.Time} }

func leaveDatePtr(d pgtype.Date) *contract.LeaveDate {
	if !d.Valid {
		return nil
	}
	v := leaveDate(d)
	return &v
}

func textPointer(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// bucketBalances is the balance of both buckets in the order of the contract, with the usable units of today.
func (b *Balances) bucketBalances(ctx context.Context, tx store.DBTX, employeeID string, today time.Time) ([]contract.LeaveBucketBalance, error) {
	balances, err := b.ledger.Balances(ctx, tx, employeeID, today)
	if err != nil {
		return nil, err
	}
	out := make([]contract.LeaveBucketBalance, len(balances))
	for i, v := range balances {
		out[i] = contract.LeaveBucketBalance{
			Bucket: contract.LeaveBucket(v.Bucket), BalanceUnits: v.Balance, HeldUnits: v.Held, AvailableUnits: v.Available,
		}
	}
	return out, nil
}

func emptyBucketBalances() []contract.LeaveBucketBalance {
	return []contract.LeaveBucketBalance{
		{Bucket: contract.LeaveBucket(bucketAnnual)},
		{Bucket: contract.LeaveBucket(bucketCompensatory)},
	}
}

// MyBalances returns the balances of the employee of the token and the next lapse (AC24). The employee comes from the
// token only. An account with no employee has two empty buckets.
func (b *Balances) MyBalances(ctx context.Context, user auth.User) (contract.ResponseLeaveMyBalances, error) {
	q := store.New(b.pool)
	employeeID, err := q.GetOwnEmployee(ctx, db.TextOrNull(user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseLeaveMyBalances{Balances: emptyBucketBalances()}, nil
	}
	if err != nil {
		return contract.ResponseLeaveMyBalances{}, fmt.Errorf("leave: get the own employee: %w", err)
	}
	today := b.businessDate()
	balances, err := b.bucketBalances(ctx, b.pool, employeeID, today)
	if err != nil {
		return contract.ResponseLeaveMyBalances{}, err
	}
	out := contract.ResponseLeaveMyBalances{Balances: balances}
	next, err := q.GetNextExpiry(ctx, store.GetNextExpiryParams{EmployeeID: employeeID, AsOf: dateValue(today)})
	switch {
	case err == nil:
		out.NextExpiry = &contract.LeaveNextExpiry{
			Bucket: contract.LeaveBucket(next.Bucket), ExpiresOn: leaveDate(next.ExpiresOn), Units: int(next.FreeUnits),
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return contract.ResponseLeaveMyBalances{}, fmt.Errorf("leave: get the next expiry: %w", err)
	}
	return out, nil
}

// referenceLabel is the display text of the source of an entry. The request number lives in permohonan, and leave
// never reads a permohonan table (data rule 6), so the label names the kind of source, not its number.
func referenceLabel(referenceType, kind string) string {
	switch referenceType {
	case "REQUEST":
		return "Permohonan cuti"
	case "OVERTIME":
		return "Kerja pada hari libur"
	case refAdjustKey:
		return "Penyesuaian HR"
	}
	switch kind {
	case kindExpire:
		return "Saldo hangus"
	case kindCarry:
		return "Saldo terbawa"
	}
	return "Jatah cuti tahunan"
}

// encodeCursor and decodeCursor make the opaque cursor of the own ledger: the date and the id of the last row.
func encodeCursor(occurredOn time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(occurredOn.Format(time.DateOnly) + "|" + id))
}

func badCursor() *httpx.AppError {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: "custom", Path: []any{"cursor"}, Message: "Cursor tidak valid"}})
}

func decodeCursor(cursor string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", badCursor()
	}
	date, id, ok := strings.Cut(string(raw), "|")
	day, parseErr := time.Parse(time.DateOnly, date)
	if !ok || parseErr != nil || !isUUIDText(id) {
		return time.Time{}, "", badCursor()
	}
	return day, id, nil
}

// isUUIDText reports whether s has the shape of the ids that the ledger makes (gen_random_uuid()::text): 36 characters,
// hyphens at 8, 13, 18, and 23, and hex digits elsewhere. PostgreSQL refuses a text with a NUL byte, so the check
// keeps that value away from the store (s23-F4).
func isUUIDText(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'):
		default:
			return false
		}
	}
	return true
}

// MyLedger returns one keyset page of the own ledger, newest first (AC24). limit 0 means the default of 30.
func (b *Balances) MyLedger(ctx context.Context, user auth.User, cursor string, limit int) (contract.ResponseLeaveMyLedger, error) {
	if limit < 1 {
		limit = defaultLedgerLimit
	}
	limit = min(limit, 100)
	params := store.ListOwnLedgerParams{Take: int32(limit + 1)} //nolint:gosec // at most 101
	if cursor != "" {
		day, id, err := decodeCursor(cursor)
		if err != nil {
			return contract.ResponseLeaveMyLedger{}, err
		}
		params.AfterOccurredOn, params.AfterID = dateValue(day), db.TextOrNull(id)
	}
	q := store.New(b.pool)
	employeeID, err := q.GetOwnEmployee(ctx, db.TextOrNull(user.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseLeaveMyLedger{Items: []contract.LeaveLedgerEntry{}}, nil
	}
	if err != nil {
		return contract.ResponseLeaveMyLedger{}, fmt.Errorf("leave: get the own employee: %w", err)
	}
	params.EmployeeID = employeeID
	rows, err := q.ListOwnLedger(ctx, params)
	if err != nil {
		return contract.ResponseLeaveMyLedger{}, fmt.Errorf("leave: list the own ledger: %w", err)
	}
	out := contract.ResponseLeaveMyLedger{Items: make([]contract.LeaveLedgerEntry, 0, min(len(rows), limit))}
	if len(rows) > limit {
		last := rows[limit-1]
		next := encodeCursor(last.OccurredOn.Time, last.ID)
		out.NextCursor = &next
		rows = rows[:limit]
	}
	for _, r := range rows {
		out.Items = append(out.Items, ledgerEntry(r.ID, r.OccurredOn, r.Kind, r.Bucket, r.BalanceUnits, r.HeldUnits, r.ReferenceType, r.ReferenceDate, r.Reason))
	}
	return out, nil
}

func ledgerEntry(id string, occurredOn pgtype.Date, kind, bucket string, balance, held int32, referenceType string, referenceDate pgtype.Date, reason pgtype.Text) contract.LeaveLedgerEntry {
	label := referenceLabel(referenceType, kind)
	return contract.LeaveLedgerEntry{
		Id: id, OccurredOn: leaveDate(occurredOn), Kind: contract.LeaveEntryKind(kind), Bucket: contract.LeaveBucket(bucket),
		BalanceUnits: int(balance), HeldUnits: int(held), ReferenceType: contract.LeaveReferenceType(referenceType),
		ReferenceLabel: &label, ReferenceDate: leaveDatePtr(referenceDate), Reason: textPointer(reason),
	}
}

// actorName is the employee name of the account that acted, then its email. A system entry has none.
func actorName(employeeName, email pgtype.Text) *string {
	switch {
	case employeeName.Valid && employeeName.String != "":
		return &employeeName.String
	case email.Valid && email.String != "":
		return &email.String
	}
	return nil
}

func ledgerEntryHr(e contract.LeaveLedgerEntry, actor *string) contract.LeaveLedgerEntryHr {
	return contract.LeaveLedgerEntryHr{
		ActorName: actor, BalanceUnits: e.BalanceUnits, Bucket: e.Bucket, HeldUnits: e.HeldUnits, Id: e.Id, Kind: e.Kind,
		OccurredOn: e.OccurredOn, Reason: e.Reason, ReferenceDate: e.ReferenceDate, ReferenceLabel: e.ReferenceLabel,
		ReferenceType: e.ReferenceType,
	}
}

func pageOffset(page, take int) (int32, int32) {
	return int32((page - 1) * take), int32(take) //nolint:gosec // page × take is at most MaxListWindow
}

func pageDefaults(page, take int) (int, int) {
	if page < 1 {
		page = 1
	}
	if take < 1 {
		take = defaultPageSize
	}
	return page, take
}

// EmployeeLedger returns one page of the ledger of one employee for HR (AC26). Out of scope is 404.
func (b *Balances) EmployeeLedger(ctx context.Context, user auth.User, employeeID string, page, take int) (contract.ResponseLeaveLedgerList, error) {
	page, take = pageDefaults(page, take)
	if err := httpx.CheckListWindow(page, take); err != nil {
		return contract.ResponseLeaveLedgerList{}, err
	}
	// The scope check and the read share one snapshot, so a company move in between never opens the other company (S05).
	var out contract.ResponseLeaveLedgerList
	err := b.readTx(ctx, func(tx pgx.Tx) error {
		if _, err := b.employeeInScope(ctx, tx, user, employeeID, false); err != nil {
			return err
		}
		q := store.New(tx)
		offset, size := pageOffset(page, take)
		rows, err := q.ListEmployeeLedger(ctx, store.ListEmployeeLedgerParams{EmployeeID: employeeID, PageOffset: offset, PageSize: size})
		if err != nil {
			return fmt.Errorf("leave: list the employee ledger: %w", err)
		}
		out = contract.ResponseLeaveLedgerList{
			Items: make([]contract.LeaveLedgerEntryHr, 0, len(rows)), Page: page, Take: take, Query: contract.QueryEcho{"page": page, "take": take},
		}
		for _, r := range rows {
			out.Total = int(r.Total)
			e := ledgerEntry(r.ID, r.OccurredOn, r.Kind, r.Bucket, r.BalanceUnits, r.HeldUnits, r.ReferenceType, r.ReferenceDate, r.Reason)
			out.Items = append(out.Items, ledgerEntryHr(e, actorName(r.ActorEmployeeName, r.ActorEmail)))
		}
		if len(rows) == 0 {
			// A page after the last one has no row to carry the total (s23-F3).
			total, err := q.CountEmployeeLedger(ctx, employeeID)
			if err != nil {
				return fmt.Errorf("leave: count the employee ledger: %w", err)
			}
			out.Total = int(total)
		}
		return nil
	})
	return out, err
}

// Detail returns the balances and the open lots of one employee for HR (AC24). Out of scope is 404.
func (b *Balances) Detail(ctx context.Context, user auth.User, employeeID string) (contract.ResponseLeaveBalanceDetail, error) {
	// The scope check, the balances, and the lots come from one snapshot (S05, AC26).
	var out contract.ResponseLeaveBalanceDetail
	err := b.readTx(ctx, func(tx pgx.Tx) error {
		emp, err := b.employeeInScope(ctx, tx, user, employeeID, false)
		if err != nil {
			return err
		}
		balances, err := b.bucketBalances(ctx, tx, employeeID, b.businessDate())
		if err != nil {
			return err
		}
		q := store.New(tx)
		lots := []contract.LeaveLot{}
		for _, bucket := range []string{bucketAnnual, bucketCompensatory} {
			rows, err := q.ListOpenLots(ctx, store.ListOpenLotsParams{EmployeeID: employeeID, Bucket: bucket})
			if err != nil {
				return fmt.Errorf("leave: list the open lots: %w", err)
			}
			for _, l := range rows {
				lot := contract.LeaveLot{
					Id: l.ID, Bucket: contract.LeaveBucket(l.Bucket), Source: contract.LeaveLotSource(l.Source),
					PeriodStart: leaveDatePtr(l.PeriodStart), PeriodEnd: leaveDatePtr(l.PeriodEnd),
					GrantedUnits: int(l.GrantedUnits), UnitsLeft: int(l.UnitsLeft), HeldUnits: int(l.HeldInLot), ExpiresOn: leaveDate(l.ExpiresOn),
				}
				if l.PeriodNo.Valid {
					n := int(l.PeriodNo.Int32)
					lot.PeriodNo = &n
				}
				lots = append(lots, lot)
			}
		}
		// First-expiring-first across both buckets (BR6).
		slices.SortStableFunc(lots, func(x, y contract.LeaveLot) int {
			if c := x.ExpiresOn.Compare(y.ExpiresOn.Time); c != 0 {
				return c
			}
			return strings.Compare(x.Id, y.Id)
		})
		out = contract.ResponseLeaveBalanceDetail{
			EmployeeId: emp.ID, EmployeeNumber: emp.EmployeeNumber, EmployeeName: emp.FullName,
			Status: contract.EmployeeStatus(emp.Status), Balances: balances, Lots: lots,
		}
		return nil
	})
	return out, err
}

// ListBalancesInput is the validated query of the HR list. An empty SortBy or SortOrder means the default.
type ListBalancesInput struct {
	Page, Take                    int
	Search, CompanyID, DivisionID string
	Status                        string
	SortBy, SortOrder             string
}

// List returns one page of the balances of the employees inside the company access list (AC24).
func (b *Balances) List(ctx context.Context, user auth.User, in ListBalancesInput) (contract.ResponseLeaveBalanceList, error) {
	page, take := pageDefaults(in.Page, in.Take)
	if err := httpx.CheckListWindow(page, take); err != nil {
		return contract.ResponseLeaveBalanceList{}, err
	}
	sortBy, sortOrder := in.SortBy, in.SortOrder
	if sortBy == "" {
		sortBy = "employee_number"
	}
	if sortOrder == "" {
		sortOrder = "asc"
	}
	scope, err := b.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseLeaveBalanceList{}, err
	}
	offset, size := pageOffset(page, take)
	today := dateValue(b.businessDate())
	pattern := db.SubstringSearchText(in.Search)
	// The rows and the count of an empty page read one snapshot.
	var rows []store.ListBalanceRowsRow
	var emptyTotal int64
	err = b.readTx(ctx, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		rows, err = q.ListBalanceRows(ctx, store.ListBalanceRowsParams{
			Today: today, ScopeAll: scope.All, CompanyIds: scopeIDs(scope), CompanyID: db.TextOrNull(in.CompanyID),
			Status: db.TextOrNull(in.Status), Pattern: pattern, DivisionID: db.TextOrNull(in.DivisionID),
			TypeCode: placement.PrimaryTypeCode, SortBy: sortBy, SortOrder: sortOrder, PageOffset: offset, PageSize: size,
		})
		if err != nil || len(rows) > 0 {
			return err
		}
		// A page after the last one has no row to carry the total (s24-F1).
		emptyTotal, err = q.CountBalanceRows(ctx, store.CountBalanceRowsParams{
			Today: today, ScopeAll: scope.All, CompanyIds: scopeIDs(scope), CompanyID: db.TextOrNull(in.CompanyID),
			Status: db.TextOrNull(in.Status), Pattern: pattern, DivisionID: db.TextOrNull(in.DivisionID), TypeCode: placement.PrimaryTypeCode,
		})
		return err
	})
	if err != nil {
		return contract.ResponseLeaveBalanceList{}, fmt.Errorf("leave: list the balances: %w", err)
	}
	echo := contract.QueryEcho{"page": page, "take": take, "sortBy": sortBy, "sortOrder": sortOrder}
	for k, v := range map[string]string{"search": in.Search, "company_id": in.CompanyID, "division_id": in.DivisionID, "status": in.Status} {
		if v != "" {
			echo[k] = v
		}
	}
	out := contract.ResponseLeaveBalanceList{Items: make([]contract.LeaveBalanceRow, 0, len(rows)), Page: page, Take: take, Query: echo, Total: int(emptyTotal)}
	for _, r := range rows {
		out.Total = int(r.Total)
		out.Items = append(out.Items, contract.LeaveBalanceRow{
			EmployeeId: r.EmployeeID, EmployeeNumber: r.EmployeeNumber, EmployeeName: r.FullName, Status: contract.EmployeeStatus(r.Status),
			AnnualUnits: int(r.AnnualUnits), CompUnits: int(r.CompUnits), HeldUnits: int(r.HeldUnits), NextExpiryOn: leaveDatePtr(r.NextExpiryOn),
		})
	}
	return out, nil
}

// Lookup returns the picker of the balance filter: id, number, and name inside the company access list.
func (b *Balances) Lookup(ctx context.Context, user auth.User, search string, take int) (contract.ResponseLeaveEmployeeLookup, error) {
	if take < 1 {
		take = defaultLookupTake
	}
	take = min(take, maxLookupTake)
	scope, err := b.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseLeaveEmployeeLookup{}, err
	}
	rows, err := store.New(b.pool).LookupBalanceEmployees(ctx, store.LookupBalanceEmployeesParams{
		ScopeAll: scope.All, CompanyIds: scopeIDs(scope), Pattern: db.SubstringSearchText(search), Take: int32(take), //nolint:gosec // at most 50
	})
	if err != nil {
		return contract.ResponseLeaveEmployeeLookup{}, fmt.Errorf("leave: lookup employees: %w", err)
	}
	var out contract.ResponseLeaveEmployeeLookup
	out.Items = make([]struct {
		EmployeeNumber string        `json:"employee_number"`
		Id             contract.Guid `json:"id"`
		Name           string        `json:"name"`
	}, len(rows))
	for i, r := range rows {
		out.Items[i].Id, out.Items[i].EmployeeNumber, out.Items[i].Name = r.ID, r.EmployeeNumber, r.FullName
	}
	return out, nil
}
