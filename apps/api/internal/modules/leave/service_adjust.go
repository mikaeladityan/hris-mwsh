package leave

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/employeestatus"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

const (
	opAdjust     = "ADJUST"
	refAdjustKey = "ADJUST_KEY"

	// lotSourceAdjust is the source of a lot that a positive adjustment makes.
	lotSourceAdjust = "ADJUST"

	// maxAdjustUnits bounds one adjustment: 1,000 days of two units (data rule 7). It protects the integer.
	maxAdjustUnits = 2 * 1000

	minAdjustReason = 10
	maxAdjustReason = 1000

	// adjustAlertPerActorPerDay is the count of adjustment operations of one actor in one business date that raises
	// the alert. A user-editable threshold would let an insider raise it (BR18, BR21).
	adjustAlertPerActorPerDay = 20
)

// AdjustInput is one manual adjustment of the balance of an employee (BR15). Units is signed half days: the caller
// converts the days of the client with unitsFromDays. Key is the reference of the idempotency record: a single
// adjustment passes AdjustKey(actor, idempotency key), and an upload row passes "<import id>:<csv row number>".
type AdjustInput struct {
	EmployeeID     string
	ActorAccountID string
	Bucket         string
	Units          int32
	Reason         string
	Key            string
	// RunID is the id of the `leave_adjustment_runs` row of an upload row. It is empty for a single adjustment.
	RunID string
}

// AdjustResult is what one adjustment did. The caller writes the activity line of the adjustment (S02). When
// AlertRaised is true, this operation was the first to pass the daily count, and the caller writes the one alert line.
type AdjustResult struct {
	Entries     []timeoffports.LedgerEntry
	Replayed    bool
	AlertRaised bool
}

// AnnualTerms are the Settings values that date the lot of a positive annual adjustment.
type AnnualTerms struct {
	// PeriodMonths is leave.annual.period_months.
	PeriodMonths int
	// ExpiryMonths is leave.annual.expiry_months.
	ExpiryMonths int
}

// AdjustKey is the idempotency reference of a single adjustment: the actor and the key of the client (S11).
func AdjustKey(actorAccountID, idempotencyKey string) string {
	return actorAccountID + ":" + idempotencyKey
}

func invalidAdjustment(message string) *httpx.AppError {
	return unprocessable("INVALID_ADJUSTMENT", message)
}

// checkAdjustReason trims the reason and counts characters, not bytes (BR15). It returns the text that is stored.
func checkAdjustReason(reason string) (string, error) {
	text := strings.TrimSpace(reason)
	n := utf8.RuneCountInString(text)
	if n < minAdjustReason || n > maxAdjustReason {
		return "", unprocessable("INVALID_REASON", fmt.Sprintf("Alasan harus %d sampai %d karakter", minAdjustReason, maxAdjustReason))
	}
	return text, nil
}

// adjustHash is the request hash of an adjustment (S11). Each field has a length prefix, so a moved separator cannot
// give the same bytes.
func adjustHash(employeeID, bucket string, units int32, reason string) []byte {
	h := sha256.New()
	for _, s := range []string{employeeID, bucket, reason} {
		fmt.Fprintf(h, "%d:%s;", len(s), s)
	}
	fmt.Fprintf(h, "%d", units)
	return h.Sum(nil)
}

// nextPeriodStart returns the first period start that is after today. The anchor is a period start: the first one is
// the join date plus a period, and a later one comes from the grant marks. Each period has the length that monthsAt
// gives on its own start date, as the grant job reads it (AC31, s20-F1).
func nextPeriodStart(anchor, today time.Time, monthsAt func(time.Time) (int, error)) (time.Time, error) {
	start := anchor
	for !start.After(today) {
		months, err := monthsAt(start)
		if err != nil {
			return time.Time{}, err
		}
		if months <= 0 || months > maxPeriodMonths {
			return time.Time{}, fmt.Errorf("leave: leave.annual.period_months is %d", months)
		}
		start = addMonths(start, months)
	}
	return start, nil
}

// annualLotExpiry is the lapse date of the lot of a positive annual adjustment: the next anniversary plus the expiry
// months (data rule 4). The anchor is the next due date of the latest grant mark, or the first period start of an
// employee that the job has not marked yet.
// It returns the start of that next period too: the lot stores it, so the expiry job finds the carry target even after
// leave.annual.expiry_months changes (s06-F1).
func (l *Ledger) annualLotExpiry(ctx context.Context, tx store.DBTX, employeeID string, joinDate, today time.Time) (periodStart, expiresOn time.Time, err error) {
	terms, err := l.settings.AnnualTerms(ctx, tx, employeeID, today)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("leave: read the annual terms: %w", err)
	}
	if terms.ExpiryMonths < 0 {
		return time.Time{}, time.Time{}, fmt.Errorf("leave: leave.annual.expiry_months is %d", terms.ExpiryMonths)
	}
	// The terms of a period are the terms on its start date, as the grant job reads them. The first period starts one
	// period after the join date, with the length read on the join date. One read gives the history of the whole range, so
	// the number of reads does not grow with the number of periods (D09, s7-F1).
	due, err := store.New(tx).GetLatestGrantNextDue(ctx, employeeID)
	hasMark := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, time.Time{}, fmt.Errorf("leave: get the latest grant mark: %w", err)
	}
	from := joinDate
	if hasMark {
		from = due.Time
	}
	to := today
	if to.Before(from) {
		to = from
	}
	history, err := l.settings.PeriodMonthsHistory(ctx, tx, employeeID, from, to)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("leave: read the period months: %w", err)
	}
	monthsAt := func(on time.Time) (int, error) { return periodMonthsOn(history, on) }
	var anchor time.Time
	if hasMark {
		anchor = due.Time
	} else {
		months, err := monthsAt(joinDate)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		if months <= 0 || months > maxPeriodMonths {
			return time.Time{}, time.Time{}, fmt.Errorf("leave: leave.annual.period_months is %d", months)
		}
		anchor = addMonths(joinDate, months)
	}
	next, err := nextPeriodStart(anchor, today, monthsAt)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return next, addMonths(next, terms.ExpiryMonths), nil
}

// adjustLotExpiry is the lapse date of the lot of a positive adjustment, by bucket (BR14, data rule 4). The period start is
// set for the annual bucket only.
func (l *Ledger) adjustLotExpiry(ctx context.Context, tx store.DBTX, employeeID, bucket string, joinDate, today time.Time) (pgtype.Date, time.Time, error) {
	if bucket == bucketAnnual {
		start, expiresOn, err := l.annualLotExpiry(ctx, tx, employeeID, joinDate, today)
		if err != nil {
			return pgtype.Date{}, time.Time{}, err
		}
		return dateValue(start), expiresOn, nil
	}
	days, err := l.settings.CompExpiryDays(ctx, tx, employeeID, today)
	if err != nil {
		return pgtype.Date{}, time.Time{}, fmt.Errorf("leave: read leave.comp.expiry_days: %w", err)
	}
	if days <= 0 {
		return pgtype.Date{}, time.Time{}, fmt.Errorf("leave: leave.comp.expiry_days is %d", days)
	}
	return pgtype.Date{}, today.AddDate(0, 0, days), nil
}

// Adjust changes the balance of one employee by a signed number of half days with a reason (BR15, AC18, AC34). It runs
// in the transaction of the caller, under the employee lock, and is idempotent by (ADJUST_KEY, Key, ADJUST): the same
// key and body replay the stored entries, and the same key with another body gives 409 IDEMPOTENCY_CONFLICT (S11).
// The scope check of the actor (404 out of scope) belongs to the caller.
func (l *Ledger) Adjust(ctx context.Context, tx timeoffports.DBTX, in AdjustInput) (AdjustResult, error) {
	if in.ActorAccountID == "" {
		return AdjustResult{}, errActorRequired
	}
	if in.EmployeeID == "" || in.Key == "" || (in.Bucket != bucketAnnual && in.Bucket != bucketCompensatory) ||
		in.Units == 0 || in.Units > maxAdjustUnits || in.Units < -maxAdjustUnits {
		return AdjustResult{}, invalidAdjustment("Penyesuaian saldo cuti tidak valid")
	}
	reason, err := checkAdjustReason(in.Reason)
	if err != nil {
		return AdjustResult{}, err
	}
	q := store.New(tx)
	own, err := q.GetEmployeeIDByAccount(ctx, db.TextOrNull(in.ActorAccountID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return AdjustResult{}, fmt.Errorf("leave: get the employee of the actor: %w", err)
	}
	if err == nil && own == in.EmployeeID {
		return AdjustResult{}, httpx.Forbidden("Saldo cuti sendiri tidak bisa disesuaikan", "SELF_ADJUST")
	}

	if err := lockEmployeeLedger(ctx, tx, in.EmployeeID); err != nil {
		return AdjustResult{}, err
	}
	hash := adjustHash(in.EmployeeID, in.Bucket, in.Units, reason)
	if op, found, err := storedOperation(ctx, tx, refAdjustKey, in.Key, opAdjust); err != nil {
		return AdjustResult{}, err
	} else if found {
		if !bytes.Equal(op.RequestHash, hash) {
			return AdjustResult{}, httpx.Conflict("Kunci idempotensi sudah dipakai untuk penyesuaian lain", "IDEMPOTENCY_CONFLICT", nil)
		}
		entries, err := replayOf(ctx, tx, op)
		return AdjustResult{Entries: entries, Replayed: true}, err
	}

	joinDate, err := q.GetEmployeeJoinDate(ctx, in.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdjustResult{}, httpx.NotFound("Karyawan tidak ditemukan", "EMPLOYEE_NOT_FOUND")
	}
	if err != nil {
		return AdjustResult{}, fmt.Errorf("leave: get the join date: %w", err)
	}
	today := l.businessDate()
	active, err := employeestatus.IsActiveOn(ctx, tx, in.EmployeeID, []time.Time{today}, l.loc)
	if err != nil {
		return AdjustResult{}, err
	}
	if !active[0] {
		return AdjustResult{}, unprocessable("EMPLOYEE_INACTIVE", "Karyawan tidak aktif, saldo cuti tidak bisa disesuaikan")
	}

	var shares []lotShare
	var expiresOn time.Time
	var periodStart pgtype.Date
	if in.Units < 0 {
		// The same plan as a hold: first-expiring-first from the free units of the usable lots, so a held unit is never
		// taken (BR4, AC34).
		shares, err = planHold(ctx, tx, in.EmployeeID, in.Bucket, -in.Units, today)
		if errors.Is(err, errInsufficientBalance) {
			return AdjustResult{}, insufficientBalance()
		}
	} else {
		periodStart, expiresOn, err = l.adjustLotExpiry(ctx, tx, in.EmployeeID, in.Bucket, joinDate.Time, today)
	}
	if err != nil {
		return AdjustResult{}, err
	}

	op, err := newOperation(ctx, tx, store.InsertOperationParams{
		OperationKind: opAdjust, EmployeeID: in.EmployeeID, ReferenceType: refAdjustKey, ReferenceID: in.Key,
		RequestHash: hash, ActorAccountID: db.TextOrNull(in.ActorAccountID), AsOf: dateValue(today),
		AdjustmentRunID: db.TextOrNull(in.RunID),
	})
	if err != nil {
		return AdjustResult{}, err
	}
	entry := func(lotID string, units int32) entryInput {
		return entryInput{
			EmployeeID: in.EmployeeID, LotID: lotID, OperationID: op.ID, Bucket: in.Bucket, Kind: kindAdjust, BalanceUnits: units,
			ReferenceType: refAdjustKey, ReferenceID: in.Key, OccurredOn: today, ActorAccountID: in.ActorAccountID, Reason: reason,
		}
	}
	// One batch writes every entry of the operation: one entry per lot, one statement (D09).
	var ins []entryInput
	if in.Units > 0 {
		lot, err := q.InsertLot(ctx, store.InsertLotParams{
			EmployeeID: in.EmployeeID, Bucket: in.Bucket, Source: lotSourceAdjust, GrantedUnits: in.Units,
			PeriodStart: periodStart, ExpiresOn: dateValue(expiresOn),
		})
		if err != nil {
			return AdjustResult{}, fmt.Errorf("leave: insert adjust lot: %w", err)
		}
		ins = append(ins, entry(lot.ID, in.Units))
	}
	for _, s := range shares {
		ins = append(ins, entry(s.LotID, -s.Units))
	}
	written, err := appendEntries(ctx, tx, ins)
	if errors.Is(err, errHeadInvariant) {
		return AdjustResult{}, insufficientBalance()
	}
	if err != nil {
		return AdjustResult{}, err
	}

	counter, err := q.BumpAdjustCounter(ctx, store.BumpAdjustCounterParams{
		ActorAccountID: in.ActorAccountID, Day: dateValue(today), Threshold: adjustAlertPerActorPerDay,
	})
	if err != nil {
		return AdjustResult{}, fmt.Errorf("leave: bump the adjust counter: %w", err)
	}
	return AdjustResult{Entries: toPortEntries(written), AlertRaised: counter.Count == adjustAlertPerActorPerDay+1}, nil
}
