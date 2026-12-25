package overtime

import (
	"net/http"
	"strings"
	"testing"
)

// The note rule of the contract (RequestOvertimeHolidayDecision): REFUSE needs 10 to 500 characters, APPROVE takes an
// optional note of 1 to 500 characters.
func TestHolidayDecisionNoteRule(t *testing.T) {
	long := strings.Repeat("a", 501)
	cases := []struct {
		name     string
		decision string
		note     string
		want     string
		invalid  bool
	}{
		{name: "approve without a note", decision: HolidayApprove, want: ""},
		{name: "approve with a blank note stores none", decision: HolidayApprove, note: "   ", want: ""},
		{name: "approve with a note", decision: HolidayApprove, note: " Sesuai absensi ", want: "Sesuai absensi"},
		{name: "approve with a note over 500", decision: HolidayApprove, note: long, invalid: true},
		{name: "refuse needs a note", decision: HolidayRefuse, invalid: true},
		{name: "refuse with a blank note", decision: HolidayRefuse, note: "          ", invalid: true},
		{name: "refuse with a short note", decision: HolidayRefuse, note: "pendek", invalid: true},
		{name: "refuse with a note", decision: HolidayRefuse, note: "Bukan hari kerja sah", want: "Bukan hari kerja sah"},
		{name: "refuse with a note over 500", decision: HolidayRefuse, note: long, invalid: true},
		{name: "unknown decision", decision: "HOLD", note: "Catatan yang cukup panjang", invalid: true},
		// tobo-r1-s22-F1: the bounds count characters, not bytes. "é" is two bytes.
		{name: "refuse with 9 characters", decision: HolidayRefuse, note: "abcdefghi", invalid: true},
		{name: "refuse with 10 characters", decision: HolidayRefuse, note: "abcdefghij", want: "abcdefghij"},
		{name: "refuse with 10 multibyte characters", decision: HolidayRefuse, note: strings.Repeat("é", 10), want: strings.Repeat("é", 10)},
		{name: "refuse with 9 multibyte characters", decision: HolidayRefuse, note: strings.Repeat("é", 9), invalid: true},
		{name: "approve with 500 multibyte characters", decision: HolidayApprove, note: strings.Repeat("é", 500), want: strings.Repeat("é", 500)},
		{name: "approve with 501 multibyte characters", decision: HolidayApprove, note: strings.Repeat("é", 501), invalid: true},
		{name: "refuse with 500 multibyte characters", decision: HolidayRefuse, note: strings.Repeat("é", 500), want: strings.Repeat("é", 500)},
		{name: "refuse with 501 multibyte characters", decision: HolidayRefuse, note: strings.Repeat("é", 501), invalid: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := holidayDecisionNote(c.decision, c.note)
			if c.invalid {
				appError(t, err, http.StatusUnprocessableEntity, "")
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("note = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// AB2, AC17: HR never decides the own record. Admin may. A caller with no employee owns no record.
func TestHolidaySelfDecisionRule(t *testing.T) {
	cases := []struct {
		name             string
		actor, employee  string
		admin, forbidden bool
	}{
		{name: "HR on another employee", actor: "e1", employee: "e2"},
		{name: "HR on the own record", actor: "e1", employee: "e1", forbidden: true},
		{name: "Admin on the own record", actor: "e1", employee: "e1", admin: true},
		{name: "account with no employee", actor: "", employee: "e1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkHolidaySelfDecision(Actor{EmployeeID: c.actor, IsAdmin: c.admin}, c.employee)
			if c.forbidden {
				appError(t, err, http.StatusForbidden, CodeSelfDecision)
				return
			}
			if err != nil {
				t.Fatalf("self decision: %v", err)
			}
		})
	}
}

// S11: the request hash binds the target and every field of the body.
func TestHolidayDecisionHashBindsTheBody(t *testing.T) {
	base := holidayDecisionHash("h1", HolidayApprove, "Sesuai absensi", 2)
	if string(base) != string(holidayDecisionHash("h1", HolidayApprove, " Sesuai absensi ", 2)) {
		t.Fatal("a trimmed note gives another hash")
	}
	for name, other := range map[string][]byte{
		"target":   holidayDecisionHash("h2", HolidayApprove, "Sesuai absensi", 2),
		"decision": holidayDecisionHash("h1", HolidayRefuse, "Sesuai absensi", 2),
		"note":     holidayDecisionHash("h1", HolidayApprove, "Catatan lain", 2),
		"revision": holidayDecisionHash("h1", HolidayApprove, "Sesuai absensi", 3),
	} {
		if string(other) == string(base) {
			t.Fatalf("%s does not change the hash", name)
		}
	}
	if n := len(base); n < 1 || n > 64 {
		t.Fatalf("hash length %d is outside the column check", n)
	}
}
