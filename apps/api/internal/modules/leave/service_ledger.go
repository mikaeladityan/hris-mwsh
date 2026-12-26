package leave

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
)

// unitsPerDay is the size of a day in ledger units. A unit is a half day (BR2). It is a code invariant: the database
// stores integers, and no float is stored or summed.
const unitsPerDay = 2

// maxDayUnits bounds one parsed day count, so unitsPerDay times the whole days never overflows an int32.
const maxDayUnits = 1 << 29

// Entry kinds (data.md → Enums).
const (
	kindGrant      = "GRANT"
	kindHold       = "HOLD"
	kindUse        = "USE"
	kindRelease    = "RELEASE"
	kindExpire     = "EXPIRE"
	kindAdjust     = "ADJUST"
	kindCompCredit = "COMP_CREDIT"
	kindCarry      = "CARRY"
	kindReversal   = "REVERSAL"
)

var (
	// errBadEntrySigns means that the units of an entry break the sign rule of its kind (data rule 1).
	errBadEntrySigns = errors.New("leave: the units of the entry break the sign rule of its kind")
	// errUnitsNotPositive means that a caller asked for zero or negative units where a positive count is needed.
	errUnitsNotPositive = errors.New("leave: the units must be positive")
	// errInsufficientBalance means that the free units of the usable lots are fewer than the units asked (BR7). The
	// caller turns it into 422 INSUFFICIENT_BALANCE.
	errInsufficientBalance = errors.New("leave: not enough free units")
	// errDaysFormat means that a day count is not a number in steps of 0.5 (BR2, BR17).
	errDaysFormat = errors.New("leave: the days must be a number in steps of 0.5")
)

// checkEntrySigns applies the sign rule of data rule 1 to one entry before it reaches the database. The CHECK per kind
// of the migration is the second guard. An unknown kind is refused.
func checkEntrySigns(kind string, balance, held int32) error {
	var ok bool
	switch kind {
	case kindGrant, kindCompCredit:
		ok = balance > 0 && held == 0
	case kindCarry:
		ok = balance != 0 && held == 0
	case kindHold:
		ok = balance == 0 && held > 0
	case kindRelease:
		ok = balance == 0 && held < 0
	case kindUse:
		ok = balance < 0 && held <= 0
	case kindExpire:
		ok = balance < 0 && held == 0
	case kindAdjust, kindReversal:
		ok = balance != 0 && held == 0
	}
	if !ok {
		return fmt.Errorf("%w: kind %q, balance %d, held %d", errBadEntrySigns, kind, balance, held)
	}
	return nil
}

// unitsFromDays converts a day count such as "2", "-1.5", or "0.5" into half-day units. It uses no float: the whole
// part and the fraction are read as text. Only the fractions .0 and .5 are valid (BR2).
func unitsFromDays(days string) (int32, error) {
	s := strings.TrimSpace(days)
	s, negative := strings.CutPrefix(s, "-")
	if !negative {
		s = strings.TrimPrefix(s, "+")
	}
	whole, fraction, _ := strings.Cut(s, ".")
	if whole == "" && fraction == "" {
		return 0, errDaysFormat // no digit at all: an empty cell, "+", "-", or "." is not zero days
	}
	if whole == "" {
		whole = "0"
	}
	// One optional sign is read above. ParseInt would take a second sign, so the whole part must be digits only.
	if strings.ContainsFunc(whole, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, errDaysFormat
	}
	n, err := strconv.ParseInt(whole, 10, 32)
	if err != nil || n < 0 || n >= maxDayUnits/unitsPerDay {
		return 0, errDaysFormat
	}
	units := int32(n) * unitsPerDay
	switch fraction {
	case "", "0":
	case "5":
		units++
	default:
		return 0, errDaysFormat
	}
	if negative {
		units = -units
	}
	return units, nil
}

// daysFromUnits shows units as days with one decimal, for example 25 gives "12.5" and -1 gives "-0.5".
func daysFromUnits(units int32) string {
	sign := ""
	if units < 0 {
		sign, units = "-", -units
	}
	tenth := "0"
	if units%unitsPerDay == 1 {
		tenth = "5"
	}
	return sign + strconv.Itoa(int(units/unitsPerDay)) + "." + tenth
}

// openLot is a lot with units left (data rule 3). HeldInLot is the sum of the held units of its entries.
type openLot struct {
	ID        string
	ExpiresOn time.Time
	UnitsLeft int32
	HeldInLot int32
}

// free is the part of the lot that no hold protects.
func (l openLot) free() int32 { return l.UnitsLeft - l.HeldInLot }

// lotShare is the part of an operation that one lot carries.
type lotShare struct {
	LotID string
	Units int32
}

// usableLots keeps the lots that a new hold may take on the business date asOf: expires_on must be after it (data
// rule 3a). Only the year, month, and day of asOf count. The input stays unchanged.
func usableLots(lots []openLot, asOf time.Time) []openLot {
	cutoff := dateValue(asOf).Time
	out := make([]openLot, 0, len(lots))
	for _, l := range lots {
		if l.ExpiresOn.After(cutoff) {
			out = append(out, l)
		}
	}
	return out
}

// usableUnitsOf is usable(asOf) of data rule 3a for lots in memory: free units of the usable lots.
func usableUnitsOf(lots []openLot, asOf time.Time) int32 {
	var total int32
	for _, l := range usableLots(lots, asOf) {
		total += max(l.free(), 0)
	}
	return total
}

// allocateFree takes units from the free part of the lots, first-expiring-first (BR6). Equal dates go by lot id, so the
// result is stable. It returns one share per lot touched. It gives errInsufficientBalance when the free units are
// fewer than units. The input stays unchanged. A caller that holds, uses, or adjusts passes the lots it may take from:
// a hold passes usableLots.
func allocateFree(lots []openLot, units int32) ([]lotShare, error) {
	if units <= 0 {
		return nil, errUnitsNotPositive
	}
	ordered := slices.Clone(lots)
	slices.SortFunc(ordered, func(a, b openLot) int {
		return cmp.Or(a.ExpiresOn.Compare(b.ExpiresOn), cmp.Compare(a.ID, b.ID))
	})
	var shares []lotShare
	left := units
	for _, l := range ordered {
		if left == 0 {
			break
		}
		take := min(max(l.free(), 0), left)
		if take == 0 {
			continue
		}
		shares = append(shares, lotShare{LotID: l.ID, Units: take})
		left -= take
	}
	if left > 0 {
		return nil, errInsufficientBalance
	}
	return shares, nil
}

// loadOpenLots reads the lots of one employee and bucket that have units left, first-expiring-first. The caller holds
// the employee lock, so the read stays true until it commits.
func loadOpenLots(ctx context.Context, tx store.DBTX, employeeID, bucket string) ([]openLot, error) {
	rows, err := store.New(tx).ListOpenLots(ctx, store.ListOpenLotsParams{EmployeeID: employeeID, Bucket: bucket})
	if err != nil {
		return nil, fmt.Errorf("leave: list open lots: %w", err)
	}
	lots := make([]openLot, 0, len(rows))
	for _, r := range rows {
		lots = append(lots, openLot{ID: r.ID, ExpiresOn: r.ExpiresOn.Time, UnitsLeft: r.UnitsLeft, HeldInLot: r.HeldInLot})
	}
	return lots, nil
}

// usableUnits reads usable(asOf) of data rule 3a from the ledger. It is net of held units: a hold of N units needs
// usableUnits >= N and subtracts nothing a second time.
func usableUnits(ctx context.Context, tx store.DBTX, employeeID, bucket string, asOf time.Time) (int32, error) {
	n, err := store.New(tx).UsableBalance(ctx, store.UsableBalanceParams{EmployeeID: employeeID, Bucket: bucket, AsOf: dateValue(asOf)})
	if err != nil {
		return 0, fmt.Errorf("leave: usable balance: %w", err)
	}
	return n, nil
}

// planHold chooses the lots of a new hold: it reads the lots, drops the lots that lapse on or before asOf, and takes
// the units first-expiring-first. It writes nothing. The caller holds the employee lock and writes one HOLD entry per
// share in the same transaction, so the plan cannot go stale. errInsufficientBalance means 422 INSUFFICIENT_BALANCE.
func planHold(ctx context.Context, tx store.DBTX, employeeID, bucket string, units int32, asOf time.Time) ([]lotShare, error) {
	lots, err := loadOpenLots(ctx, tx, employeeID, bucket)
	if err != nil {
		return nil, err
	}
	return allocateFree(usableLots(lots, asOf), units)
}
