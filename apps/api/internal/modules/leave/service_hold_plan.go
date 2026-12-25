package leave

import (
	"errors"
	"slices"
	"time"
)

var (
	// errUseDays means that the days of a USE do not fit the held units: the units of the hold must be at least one
	// per day and at most two per day (BR2, BR9).
	errUseDays = errors.New("leave: the held units do not fit the days")
	// errNothingToReverse means that a day of a cancellation has no USE left to give back: the day was never used,
	// or an earlier cancellation already returned it.
	errNothingToReverse = errors.New("leave: no used units are left to reverse for the day")
)

// splitDayUnits spreads the held units of a request over its days. A whole day is two units and a half day is one
// unit. The port gives only the dates, so the half days are the last dates: the units are an accounting detail, and
// the sum per lot is what the ledger keeps exact (data rule 3).
func splitDayUnits(total int32, days int) ([]int32, error) {
	if days < 1 || int(total) < days || int(total) > days*unitsPerDay {
		return nil, errUseDays
	}
	halves := days*unitsPerDay - int(total)
	out := make([]int32, days)
	for i := range out {
		out[i] = unitsPerDay
		if i >= days-halves {
			out[i] = 1
		}
	}
	return out, nil
}

// dayLotUnits is the part of one day that one lot carries. Day is the index in the list of days.
type dayLotUnits struct {
	Day   int
	LotID string
	Units int32
}

// allocateUse converts the held units of the hold lot by lot, in the order of held, into the days. The sum of held
// must equal the sum of dayUnits. The input stays unchanged.
func allocateUse(held []lotShare, dayUnits []int32) ([]dayLotUnits, error) {
	var heldTotal, dayTotal int32
	for _, h := range held {
		heldTotal += h.Units
	}
	for _, u := range dayUnits {
		dayTotal += u
	}
	if heldTotal != dayTotal {
		return nil, errUseDays
	}
	left := slices.Clone(held)
	var rows []dayLotUnits
	lot := 0
	for day, need := range dayUnits {
		for need > 0 {
			take := min(left[lot].Units, need)
			if take > 0 {
				rows = append(rows, dayLotUnits{Day: day, LotID: left[lot].LotID, Units: take})
				left[lot].Units -= take
				need -= take
			}
			if left[lot].Units == 0 {
				lot++
			}
		}
	}
	return rows, nil
}

// useRow is units of one lot on one day. Units are a positive magnitude.
type useRow struct {
	LotID string
	Day   time.Time
	Units int32
}

// planReverse chooses what a cancellation gives back: for each requested day, the USE units of each lot minus the
// units that earlier cancellations already reversed on the same lot and day. A requested day with nothing left gives
// errNothingToReverse, so a second cancellation of a returned day never doubles the balance. Duplicate days count
// once. The result keeps the order of the used rows.
func planReverse(used, reversed []useRow, days []time.Time) ([]useRow, error) {
	type key struct {
		lot string
		day string
	}
	done := map[key]int32{}
	for _, r := range reversed {
		done[key{r.LotID, r.Day.Format(time.DateOnly)}] += r.Units
	}
	wanted := map[string]bool{}
	for _, d := range days {
		wanted[d.Format(time.DateOnly)] = true
	}
	var out []useRow
	gave := map[string]bool{}
	for _, u := range used {
		dayKey := u.Day.Format(time.DateOnly)
		if !wanted[dayKey] {
			continue
		}
		left := u.Units - done[key{u.LotID, dayKey}]
		if left > 0 {
			out = append(out, useRow{LotID: u.LotID, Day: u.Day, Units: left})
			gave[dayKey] = true
		}
	}
	for dayKey := range wanted {
		if !gave[dayKey] {
			return nil, errNothingToReverse
		}
	}
	return out, nil
}
