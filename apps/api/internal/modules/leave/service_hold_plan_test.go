package leave

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestLeaveSplitDayUnits(t *testing.T) {
	tests := []struct {
		name  string
		total int32
		days  int
		want  []int32
		err   bool
	}{
		{"three whole days", 6, 3, []int32{2, 2, 2}, false},
		{"the half day is the last day", 5, 3, []int32{2, 2, 1}, false},
		{"three half days", 3, 3, []int32{1, 1, 1}, false},
		{"one half day", 1, 1, []int32{1}, false},
		{"too many units for the days", 7, 3, nil, true},
		{"too few units for the days", 2, 3, nil, true},
		{"no day", 1, 0, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := splitDayUnits(tc.total, tc.days)
			if tc.err {
				if !errors.Is(err, errUseDays) {
					t.Fatalf("err = %v, want errUseDays", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("splitDayUnits(%d, %d) = %v, %v; want %v", tc.total, tc.days, got, err, tc.want)
			}
		})
	}
}

// The USE of a day takes the held units of the lots of the hold in the same order as the hold, so no lot is skipped.
func TestLeaveAllocateUseAcrossDaysAndLots(t *testing.T) {
	held := []lotShare{{LotID: "A", Units: 3}, {LotID: "B", Units: 3}}

	got, err := allocateUse(held, []int32{2, 2, 2})
	if err != nil {
		t.Fatal(err)
	}
	want := []dayLotUnits{{0, "A", 2}, {1, "A", 1}, {1, "B", 1}, {2, "B", 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("allocateUse = %v, want %v", got, want)
	}

	if _, err := allocateUse(held, []int32{2, 2}); !errors.Is(err, errUseDays) {
		t.Fatalf("held 6 against 4 day units: err = %v, want errUseDays", err)
	}
	if held[0].Units != 3 || held[1].Units != 3 {
		t.Fatalf("the input changed: %v", held)
	}
}

func TestLeavePlanReverseSkipsUnitsAlreadyReversed(t *testing.T) {
	d1, d2 := day("2027-03-01"), day("2027-03-02")
	used := []useRow{{LotID: "A", Day: d1, Units: 2}, {LotID: "A", Day: d2, Units: 2}}
	reversed := []useRow{{LotID: "A", Day: d1, Units: 2}}

	// Day 1 came back with the first cancellation. A second cancellation of day 1 has nothing to give back.
	if _, err := planReverse(used, reversed, []time.Time{d1}); !errors.Is(err, errNothingToReverse) {
		t.Fatalf("err = %v, want errNothingToReverse", err)
	}
	got, err := planReverse(used, reversed, []time.Time{d2})
	if err != nil || !reflect.DeepEqual(got, []useRow{{LotID: "A", Day: d2, Units: 2}}) {
		t.Fatalf("planReverse(day 2) = %v, %v", got, err)
	}
	// A day with no USE at all is refused too.
	if _, err := planReverse(used, nil, []time.Time{day("2027-03-09")}); !errors.Is(err, errNothingToReverse) {
		t.Fatalf("unknown day: err = %v, want errNothingToReverse", err)
	}
}

// One cancellation that names two days refuses as a whole when one day came back already (BR17, AC28, s26-F1).
func TestLeavePlanReverseRefusesTheWholeCancellation(t *testing.T) {
	d1, d2 := day("2027-03-01"), day("2027-03-02")
	used := []useRow{{LotID: "A", Day: d1, Units: 2}, {LotID: "A", Day: d2, Units: 2}}
	reversed := []useRow{{LotID: "A", Day: d1, Units: 2}}
	got, err := planReverse(used, reversed, []time.Time{d1, d2})
	if got != nil || !errors.Is(err, errNothingToReverse) {
		t.Fatalf("planReverse(day 1 and day 2) = %v, %v; want nil and errNothingToReverse", got, err)
	}
}

// The batch applies one summed delta per bucket, in a fixed bucket order (D09).
func TestLeaveSumHeadDeltas(t *testing.T) {
	ins := []entryInput{
		{Bucket: "COMPENSATORY", BalanceUnits: -2, HeldUnits: -2},
		{Bucket: "ANNUAL", BalanceUnits: -1, HeldUnits: -1},
		{Bucket: "ANNUAL", BalanceUnits: -3, HeldUnits: -3},
		{Bucket: "ANNUAL", HeldUnits: 4},
	}
	want := []headDelta{{Bucket: "ANNUAL", BalanceDelta: -4, HeldDelta: 0}, {Bucket: "COMPENSATORY", BalanceDelta: -2, HeldDelta: -2}}
	if got := sumHeadDeltas(ins); !reflect.DeepEqual(got, want) {
		t.Fatalf("sumHeadDeltas = %v, want %v", got, want)
	}
}

func TestLeaveReverseKeepsOneLotPerUse(t *testing.T) {
	d1 := day("2027-03-01")
	used := []useRow{{LotID: "A", Day: d1, Units: 1}, {LotID: "B", Day: d1, Units: 1}}
	got, err := planReverse(used, []useRow{{LotID: "A", Day: d1, Units: 1}}, []time.Time{d1})
	if err != nil || !reflect.DeepEqual(got, []useRow{{LotID: "B", Day: d1, Units: 1}}) {
		t.Fatalf("planReverse = %v, %v; want the lot B part only", got, err)
	}
}

// BR13: the document rule of the type gives the two attachment flags. FROM_NTH_DAY is allowed from the start and is
// required by the threshold of the request, so the type alone does not require it.
func TestLeaveTypeAttachmentFlags(t *testing.T) {
	for rule, want := range map[string][2]bool{
		"NEVER":        {false, false},
		"FROM_NTH_DAY": {false, true},
		"ALWAYS":       {true, true},
	} {
		required, allowed := attachmentFlags(rule)
		if required != want[0] || allowed != want[1] {
			t.Errorf("attachmentFlags(%q) = %v, %v; want %v", rule, required, allowed, want)
		}
	}
}
