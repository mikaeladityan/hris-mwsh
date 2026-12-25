package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
)

// The first values of the two percent keys (settings/delta-time-off.md §4). Where a key has no version on a
// day, the value of this day is the first value, so the pair check reads it as the fallback.
const (
	firstFullDayMinPercent = 100
	firstHalfDayMinPercent = 50
)

// pairLockNamespace is the advisory lock of the percent pair (the lock registry row "settings threshold pair",
// backend-database/references/queries.md). Its second key is the constant pairLockKey.
const (
	pairLockNamespace int32 = 7_312_002
	pairLockKey             = "overtime.holiday_work.min_percent"
)

// percentVersion is one live global version of a percent key. To is the exclusive end; nil is open-ended.
type percentVersion struct {
	From  time.Time
	To    *time.Time
	Value int
}

// percentOn returns the value of the key on the day: the live version that covers it, or the first value.
func percentOn(versions []percentVersion, day time.Time, first int) int {
	for _, v := range versions {
		if !day.Before(v.From) && (v.To == nil || day.Before(*v.To)) {
			return v.Value
		}
	}
	return first
}

// firstPairViolation checks half <= full on `since` and on every start date and exclusive end date of both
// keys that is not before `since`. A value only changes on such a date, so the check covers every day from
// `since` on. It returns the first day on which half is above full.
func firstPairViolation(full, half []percentVersion, since time.Time) (time.Time, bool) {
	days := []time.Time{since}
	for _, v := range slices.Concat(full, half) {
		for _, d := range []*time.Time{&v.From, v.To} {
			if d != nil && !d.Before(since) {
				days = append(days, *d)
			}
		}
	}
	slices.SortFunc(days, func(a, b time.Time) int { return a.Compare(b) })
	for _, day := range days {
		if percentOn(half, day, firstHalfDayMinPercent) > percentOn(full, day, firstFullDayMinPercent) {
			return day, true
		}
	}
	return time.Time{}, false
}

// earlierDay returns the earlier of two days.
func earlierDay(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// isPairKey reports whether the key is one of the two percent keys.
func isPairKey(key string) bool {
	return key == KeyOvertimeHolidayFullDayMinPct.String() || key == KeyOvertimeHolidayHalfDayMinPct.String()
}

// lockPair takes the pair lock for a write of one of the two keys. It does nothing for another key. A scope
// lock is held first, so the lock order is the same on every path.
func lockPair(ctx context.Context, q *store.Queries, key string) error {
	if !isPairKey(key) {
		return nil
	}
	return lockScope(ctx, q, pairLockNamespace, pairLockKey)
}

// checkPair refuses a write that leaves half above full on any boundary date from `since` on (422
// INVALID_RANGE). The caller holds the pair lock and has written the change in the same transaction, so a
// refusal rolls the write back. It does nothing for another key.
func checkPair(ctx context.Context, q *store.Queries, key string, since time.Time) error {
	if !isPairKey(key) {
		return nil
	}
	full, err := listPercentVersions(ctx, q, KeyOvertimeHolidayFullDayMinPct.String())
	if err != nil {
		return err
	}
	half, err := listPercentVersions(ctx, q, KeyOvertimeHolidayHalfDayMinPct.String())
	if err != nil {
		return err
	}
	day, found := firstPairViolation(full, half, dayOf(since))
	if !found {
		return nil
	}
	return invalid("INVALID_RANGE",
		fmt.Sprintf("Ambang setengah hari tidak boleh di atas ambang satu hari penuh. Aturan ini dilanggar pada %s", day.Format("2006-01-02")),
		"value")
}

func listPercentVersions(ctx context.Context, q *store.Queries, key string) ([]percentVersion, error) {
	rows, err := q.ListGlobalVersionRanges(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("list global versions of %q: %w", key, err)
	}
	out := make([]percentVersion, 0, len(rows))
	for _, r := range rows {
		var value int
		if err := json.Unmarshal(r.Value, &value); err != nil {
			return nil, fmt.Errorf("read the value of version %s of %q: %w", r.ID, key, err)
		}
		v := percentVersion{From: dayOf(r.EffectiveFrom.Time), Value: value}
		if r.EffectiveTo.Valid {
			end := dayOf(r.EffectiveTo.Time)
			v.To = &end
		}
		out = append(out, v)
	}
	return out, nil
}
