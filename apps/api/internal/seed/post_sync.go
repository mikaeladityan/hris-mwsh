package seed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed/store"
)

// This file is the post-sync seed of the time off module (plan T68, docs/modules/leave/README.md BR11, and
// docs/modules/settings/delta-time-off.md §4). cmd/migrate runs it after goose and the catalog sync.
// It writes the data that the catalog registry cannot carry: a sensitive Settings key has no first value in the
// registry (BR14), and the list items of "leave_type" belong to the leave module.
//
// Every row is create-only. A second run changes nothing, and it never undoes an edit of HR: an item, an attribute
// row, or a version that exists stays as it is. The first values are defaults that HR confirms before go-live.

// leaveTypeSeed is one item of the list "leave_type" and its attributes (BR11).
type leaveTypeSeed struct {
	Code, Name         string
	Deducts            string
	Paid               bool
	DocumentRule       string
	CountBasis         string
	AllowsHalfDay      bool
	ExcusesAttendance  bool
	EligibleGender     string // empty: every gender
	MaxDaysPerRequest  int    // 0: the global value applies
	BackdateMaxWorkDay *int   // nil: the global value applies
	AttachmentFromDay  *int   // nil: the global value applies
}

func intp(n int) *int { return &n }

// The ten first leave types. The day counts follow UU 13/2003 as read in secondary sources (leave README ASSUMPTION A7).
// "Tugas luar" (business travel) deducts no balance and excuses no attendance (decision 10). A type with no
// MaxDaysPerRequest uses the global value.
var leaveTypeSeeds = []leaveTypeSeed{
	{Code: "ANNUAL", Name: "Tahunan", Deducts: "ANNUAL", Paid: true, DocumentRule: "NEVER", CountBasis: "WORK_DAYS",
		AllowsHalfDay: true, ExcusesAttendance: true, MaxDaysPerRequest: 12, BackdateMaxWorkDay: intp(0)},
	{Code: "SICK", Name: "Sakit", Deducts: "NONE", Paid: true, DocumentRule: "FROM_NTH_DAY", CountBasis: "WORK_DAYS",
		ExcusesAttendance: true, BackdateMaxWorkDay: intp(3), AttachmentFromDay: intp(3)},
	{Code: "MENSTRUAL", Name: "Haid", Deducts: "NONE", Paid: true, DocumentRule: "NEVER", CountBasis: "WORK_DAYS",
		ExcusesAttendance: true, EligibleGender: "FEMALE", MaxDaysPerRequest: 2},
	{Code: "MATERNITY", Name: "Melahirkan", Deducts: "NONE", Paid: true, DocumentRule: "ALWAYS", CountBasis: "CALENDAR_DAYS",
		ExcusesAttendance: true, EligibleGender: "FEMALE", MaxDaysPerRequest: 90},
	{Code: "MARRIAGE", Name: "Menikah", Deducts: "NONE", Paid: true, DocumentRule: "ALWAYS", CountBasis: "WORK_DAYS",
		ExcusesAttendance: true, MaxDaysPerRequest: 3},
	{Code: "BEREAVEMENT", Name: "Keluarga meninggal", Deducts: "NONE", Paid: true, DocumentRule: "NEVER", CountBasis: "WORK_DAYS",
		ExcusesAttendance: true, MaxDaysPerRequest: 2},
	{Code: "SPECIAL", Name: "Izin khusus lain", Deducts: "NONE", Paid: true, DocumentRule: "NEVER", CountBasis: "WORK_DAYS",
		AllowsHalfDay: true, ExcusesAttendance: true},
	{Code: "UNPAID", Name: "Tanpa upah", Deducts: "NONE", Paid: false, DocumentRule: "NEVER", CountBasis: "WORK_DAYS",
		AllowsHalfDay: true, ExcusesAttendance: true},
	{Code: "COMPENSATORY", Name: "Cuti pengganti", Deducts: "COMPENSATORY", Paid: true, DocumentRule: "NEVER", CountBasis: "WORK_DAYS",
		AllowsHalfDay: true, ExcusesAttendance: true},
	{Code: "BUSINESS_TRIP", Name: "Tugas luar", Deducts: "NONE", Paid: true, DocumentRule: "NEVER", CountBasis: "WORK_DAYS",
		AllowsHalfDay: false, ExcusesAttendance: false},
}

// Keys of the sensitive parameters. The strings equal the catalog keys. A key that the registry lacks breaks the foreign key,
// so TestPostSyncSeedEmptyDatabase fails.
const (
	keyAnnualDays           = "leave.annual.days"
	keyAnnualEligible       = "leave.annual.eligible"
	keyAnnualPeriodMonths   = "leave.annual.period_months"
	keyAnnualExpiryMonths   = "leave.annual.expiry_months"
	keyAnnualCarryOverMax   = "leave.annual.carry_over_max_days"
	keyCompExpiryDays       = "leave.comp.expiry_days"
	keyTypeMaxDaysPerReq    = "leave.type.max_days_per_request"
	keyBackdateMaxWorkDays  = "permohonan.backdate.max_work_days"
	keyAttachmentFromDay    = "permohonan.attachment.from_day"
	keyOvertimeEligible     = "overtime.eligible"
	keyOvertimeMaxPerDay    = "overtime.max_minutes_per_day"
	keyOvertimeMaxPerWeek   = "overtime.max_minutes_per_week"
	keyOvertimeFullDayPct   = "overtime.holiday_work.full_day_min_percent"
	keyOvertimeHalfDayPct   = "overtime.holiday_work.half_day_min_percent"
	leaveCursorGrantDefault = "annual_grant"
)

// globalSeeds are the first global values of the sensitive time off keys, as JSON.
// Sick leave without a note is at most 2 days, so the attachment starts on day 3 (user decision 2026-12-26).
var globalSeeds = []struct{ Key, Value string }{
	{keyAnnualDays, "12"},
	{keyAnnualEligible, "true"},
	{keyAnnualPeriodMonths, "12"},
	{keyAnnualExpiryMonths, "6"},
	{keyAnnualCarryOverMax, "0"},
	{keyCompExpiryDays, "90"},
	{keyTypeMaxDaysPerReq, "30"},
	{keyBackdateMaxWorkDays, "1"},
	{keyAttachmentFromDay, "3"},
	{keyOvertimeEligible, "true"},
	{keyOvertimeMaxPerDay, "240"},
	{keyOvertimeMaxPerWeek, "1080"},
	{keyOvertimeFullDayPct, "100"},
	{keyOvertimeHalfDayPct, "50"},
}

// seedHeldFrom is the start of the first value of leave.annual.period_months. The key is the one global value that the
// leave ledger reads on a past date: the first annual adjustment of an employee reads the period length on the join
// date, which is before the go-live date. The other global keys are read on the business date, so they start on the
// go-live date. The value holds from 1900-01-01, earlier than any join date that HR can enter (towire-r1-s14-F1, BR3).
//
// The per-type versions start on the same fixed date, not on the day of the run: a run on a later day must not leave a
// gap that a later global change fills with the wrong value (towire-r2-s3-F2, BR13). A database that an older run
// seeded with a later start gets the empty range filled before the first live version (towire-r2-s3-F1).
var seedHeldFrom = time.Date(1900, time.January, 1, 0, 0, 0, 0, time.UTC)

// PostSyncResult counts the rows that one run wrote. A second run reports zero in every field.
type PostSyncResult struct {
	LeaveTypes, LeaveTypeAttributes, GlobalVersions, LeaveTypeVersions, Cursors int
}

// Changed reports whether the run wrote a row.
func (r PostSyncResult) Changed() bool {
	return r.LeaveTypes+r.LeaveTypeAttributes+r.GlobalVersions+r.LeaveTypeVersions+r.Cursors > 0
}

// String is the line that cmd/migrate prints.
func (r PostSyncResult) String() string {
	return fmt.Sprintf("post-sync seed: %d leave types, %d type attribute rows, %d global versions, %d leave type versions, %d leave cursors",
		r.LeaveTypes, r.LeaveTypeAttributes, r.GlobalVersions, r.LeaveTypeVersions, r.Cursors)
}

// PostSync writes the time off seed in one transaction. today is the business date in the zone of
// BUSINESS_TIME_ZONE: the effective date of the versions and the first date of the annual grant job
// (CURRENT_DATE would follow the session zone). It runs under the lock of the catalog sync, so two runs take turns.
// It fails when the catalog sync has not run, because a parameter row is missing.
func PostSync(ctx context.Context, pool *pgxpool.Pool, today time.Time) (PostSyncResult, error) {
	var result PostSyncResult
	day := pgtype.Date{Time: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	held := pgtype.Date{Time: seedHeldFrom, Valid: true}
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if err := dbstore.New(tx).LockCatalogSync(ctx); err != nil {
			return fmt.Errorf("post-sync seed: lock: %w", err)
		}
		q := store.New(tx)
		if err := q.EnsureSeedLeaveTypeKind(ctx); err != nil {
			return fmt.Errorf("post-sync seed: leave type kind: %w", err)
		}
		ids := make(map[string]string, len(leaveTypeSeeds))
		var sortOrder int32
		for _, t := range leaveTypeSeeds {
			sortOrder += 10
			id, created, err := ensureLeaveTypeItem(ctx, q, t, sortOrder)
			if err != nil {
				return err
			}
			ids[t.Code] = id
			if created {
				result.LeaveTypes++
			}
			n, err := q.InsertSeedLeaveTypeAttributes(ctx, store.InsertSeedLeaveTypeAttributesParams{
				ItemID: id, Deducts: t.Deducts, Paid: t.Paid, DocumentRule: t.DocumentRule, CountBasis: t.CountBasis,
				AllowsHalfDay: t.AllowsHalfDay, ExcusesAttendance: t.ExcusesAttendance,
				EligibleGender: pgtype.Text{String: t.EligibleGender, Valid: t.EligibleGender != ""},
			})
			if err != nil {
				return fmt.Errorf("post-sync seed: attributes of %s: %w", t.Code, err)
			}
			result.LeaveTypeAttributes += int(n)
		}
		for _, g := range globalSeeds {
			from := day
			if g.Key == keyAnnualPeriodMonths {
				from = held
			}
			n, err := q.InsertSeedGlobalVersion(ctx, store.InsertSeedGlobalVersionParams{
				ParameterKey: g.Key, Value: []byte(g.Value), EffectiveFrom: from,
			})
			if err != nil {
				return fmt.Errorf("post-sync seed: global value of %s: %w", g.Key, err)
			}
			result.GlobalVersions += int(n)
			if g.Key == keyAnnualPeriodMonths {
				filled, err := q.BackfillSeedGlobalHistory(ctx, store.BackfillSeedGlobalHistoryParams{ParameterKey: g.Key, HeldFrom: held})
				if err != nil {
					return fmt.Errorf("post-sync seed: fill the history of %s: %w", g.Key, err)
				}
				result.GlobalVersions += int(filled)
			}
		}
		for _, t := range leaveTypeSeeds {
			if t.MaxDaysPerRequest > 0 {
				n, err := seedTypeVersion(ctx, q, keyTypeMaxDaysPerReq, ids[t.Code], t.MaxDaysPerRequest, held)
				if err != nil {
					return err
				}
				result.LeaveTypeVersions += n
			}
			if t.BackdateMaxWorkDay != nil {
				n, err := seedTypeVersion(ctx, q, keyBackdateMaxWorkDays, ids[t.Code], *t.BackdateMaxWorkDay, held)
				if err != nil {
					return err
				}
				result.LeaveTypeVersions += n
			}
			// Sick leave keeps its own threshold: a later change of the global value must not move it (BR13).
			if t.AttachmentFromDay != nil {
				n, err := seedTypeVersion(ctx, q, keyAttachmentFromDay, ids[t.Code], *t.AttachmentFromDay, held)
				if err != nil {
					return err
				}
				result.LeaveTypeVersions += n
			}
		}
		n, err := q.InsertSeedLeaveCursor(ctx, day)
		if err != nil {
			return fmt.Errorf("post-sync seed: leave cursor %s: %w", leaveCursorGrantDefault, err)
		}
		result.Cursors += int(n)
		return nil
	})
	if err != nil {
		return PostSyncResult{}, err
	}
	return result, nil
}

// ensureLeaveTypeItem inserts the item of a type, or finds the item that already holds the code.
func ensureLeaveTypeItem(ctx context.Context, q *store.Queries, t leaveTypeSeed, sortOrder int32) (id string, created bool, err error) {
	id, err = q.InsertSeedLeaveTypeItem(ctx, store.InsertSeedLeaveTypeItemParams{Code: t.Code, Name: t.Name, SortOrder: sortOrder})
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, fmt.Errorf("post-sync seed: item %s: %w", t.Code, err)
	}
	id, err = q.FindSeedLeaveTypeItem(ctx, t.Code)
	if err != nil {
		return "", false, fmt.Errorf("post-sync seed: find item %s: %w", t.Code, err)
	}
	return id, false, nil
}

// seedTypeVersion writes the first value of a key for one leave type, from the fixed start date. When a version exists
// already and starts later, it fills the range before it.
func seedTypeVersion(ctx context.Context, q *store.Queries, key, itemID string, value int, held pgtype.Date) (int, error) {
	seedValue := []byte(fmt.Sprintf("%d", value))
	n, err := q.InsertSeedLeaveTypeVersion(ctx, store.InsertSeedLeaveTypeVersionParams{
		ParameterKey: key, LeaveTypeID: itemID, Value: seedValue, EffectiveFrom: held,
	})
	if err != nil {
		return 0, fmt.Errorf("post-sync seed: %s for a leave type: %w", key, err)
	}
	filled, err := q.BackfillSeedLeaveTypeHistory(ctx, store.BackfillSeedLeaveTypeHistoryParams{
		ParameterKey: key, LeaveTypeID: itemID, Value: seedValue, HeldFrom: held,
	})
	if err != nil {
		return 0, fmt.Errorf("post-sync seed: fill the history of %s for a leave type: %w", key, err)
	}
	return int(n) + int(filled), nil
}
