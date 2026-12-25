package permohonan

// Pure tests of the sick chain re-check at approval (plan T86, BR13, AC30). The reads and the work calendar are fakes,
// so no database is needed. The lock, the two arrival orders, and the 422 on a real request are in
// service_chain_db_test.go.

import (
	"context"
	"testing"
	"time"
)

func TestSickChainNeedsFile_AC30(t *testing.T) {
	mon, tue := day(2027, time.January, 18), day(2027, time.January, 19)
	cases := []struct {
		name     string
		snap     typeSnapshot
		approved []time.Time
		dates    []time.Time
		want     bool
	}{
		{"no neighbour and chain 1 stays below the number", typeSnapshot{AttachmentFromDay: 2}, nil, []time.Time{mon}, false},
		{"an approved day after the end makes the chain 2", typeSnapshot{AttachmentFromDay: 2}, []time.Time{tue}, []time.Time{mon}, true},
		{"an approved day before the start makes the chain 2", typeSnapshot{AttachmentFromDay: 2}, []time.Time{mon}, []time.Time{tue}, true},
		{"the weekend does not break the chain", typeSnapshot{AttachmentFromDay: 2}, []time.Time{day(2027, time.January, 15)}, []time.Time{mon}, true},
		{"a gap of one work day breaks the chain", typeSnapshot{AttachmentFromDay: 2}, []time.Time{day(2027, time.January, 20)}, []time.Time{mon}, false},
		{"the requested days alone reach the number", typeSnapshot{AttachmentFromDay: 2}, nil, []time.Time{mon, tue}, true},
		{"a type that always needs a file", typeSnapshot{AttachmentRequired: true}, nil, []time.Time{mon}, true},
		{"a type with no rule never needs a file", typeSnapshot{}, []time.Time{tue}, []time.Time{mon}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.reads.approved = c.approved
			got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), c.snap, "emp", typeSick, c.dates)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("needs a file = %v, want %v", got, c.want)
			}
		})
	}
}

func TestSickChainRuleKeepsLaterOrder(t *testing.T) {
	// BR13 reads the number from the snapshot of the request (BR12), never from the type in force now.
	e := newEnv(t)
	e.reads.approved = []time.Time{day(2027, time.January, 19)}
	snap := typeSnapshot{AttachmentFromDay: 3}
	got, err := e.svc.attachmentNeededAtApproval(context.Background(), nil, e.svc.reads(nil), snap, "emp", typeSick, []time.Time{day(2027, time.January, 18)})
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Fatal("a chain of 2 needs a file with the snapshot number 3")
	}
}
