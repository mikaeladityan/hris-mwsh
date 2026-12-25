package approval_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
)

// Pure tests: a fake manager reader replaces placement, so no database is needed.

type call struct {
	employee string
	date     time.Time
}

// fakeManagers maps an employee to the manager and records each call.
func fakeManagers(m map[string]string, calls *[]call) approval.ManagerFunc {
	return func(_ context.Context, employeeID string, date time.Time) (string, bool, error) {
		if calls != nil {
			*calls = append(*calls, call{employeeID, date})
		}
		mgr, ok := m[employeeID]
		return mgr, ok, nil
	}
}

var onDate = time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC)

func atasanStep(order int) approval.Step {
	return approval.Step{Order: order, ApproverKind: approval.KindAtasan, EscalationPermission: "company:access:all", TimeLimitHours: 72}
}

func keyStep(order int, key string) approval.Step {
	return approval.Step{Order: order, ApproverKind: approval.KindPermission, ApproverPermission: key, EscalationPermission: "company:access:all", TimeLimitHours: 48}
}

func plan(t *testing.T, mgr approval.ManagerFunc, subject, hrKey string, steps ...approval.Step) []approval.PlannedStep {
	t.Helper()
	got, err := approval.PlanSteps(context.Background(), mgr, approval.PlanInput{
		Workflow: approval.Workflow{Steps: steps}, SubjectEmployeeID: subject, OnDate: onDate, HRStepKey: hrKey,
	})
	if err != nil {
		t.Fatalf("PlanSteps: %v", err)
	}
	return got
}

func TestApprovalAtasanResolvesTheManagerOfTheSubject(t *testing.T) {
	var calls []call
	got := plan(t, fakeManagers(map[string]string{"emp": "boss"}, &calls), "emp", approval.HRStepPermohonan, atasanStep(1))
	if len(got) != 1 || got[0].Status != approval.StepWaiting || got[0].ApproverEmployeeID != "boss" || got[0].ApproverKind != approval.KindAtasan {
		t.Fatalf("unexpected plan: %+v", got)
	}
	if len(calls) != 1 || calls[0].employee != "emp" || !calls[0].date.Equal(onDate) {
		t.Fatalf("manager must be read for the subject on the date: %+v", calls)
	}
}

// AC35: an ATASAN step with no Atasan on the date is skipped and the HR fallback step is added.
func TestApprovalAtasanSkip_AC35(t *testing.T) {
	got := plan(t, fakeManagers(nil, nil), "emp", approval.HRStepPermohonan, atasanStep(1))
	if len(got) != 2 {
		t.Fatalf("want the skipped step and the HR step, got %+v", got)
	}
	if got[0].Status != approval.StepSkipped || got[0].ApproverEmployeeID != "" {
		t.Fatalf("step 1 must be skipped: %+v", got[0])
	}
	if got[1].Status != approval.StepWaiting {
		t.Fatalf("the HR step must wait: %+v", got[1])
	}
}

// A requester who is their own approver is skipped as well.
func TestApprovalAtasanSkipWhenManagerIsTheSubject(t *testing.T) {
	got := plan(t, fakeManagers(map[string]string{"emp": "emp"}, nil), "emp", approval.HRStepPermohonan, atasanStep(1))
	if got[0].Status != approval.StepSkipped || got[0].ApproverEmployeeID != "" {
		t.Fatalf("step 1 must be skipped: %+v", got[0])
	}
}

func TestApprovalHRFallback(t *testing.T) {
	cases := []struct {
		name, hrKey string
	}{
		{"permohonan", approval.HRStepPermohonan},
		{"overtime", approval.HRStepOvertime},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := plan(t, fakeManagers(nil, nil), "emp", c.hrKey, atasanStep(1))
			hr := got[len(got)-1]
			if hr.ApproverKind != approval.KindPermission || hr.ApproverPermission != c.hrKey || hr.Status != approval.StepWaiting || !hr.HRFallback {
				t.Fatalf("bad HR step: %+v", hr)
			}
			if hr.Order != 2 || hr.EscalationPermission != "company:access:all" || hr.TimeLimitHours != 72 {
				t.Fatalf("HR step must follow the last step and copy its escalation and limit: %+v", hr)
			}
		})
	}
}

// A stored HR step after a skipped ATASAN step is the fallback: no second HR step is added.
func TestApprovalHRFallbackNotAddedWhenAStepWaits(t *testing.T) {
	got := plan(t, fakeManagers(nil, nil), "emp", approval.HRStepPermohonan, atasanStep(1), keyStep(2, approval.HRStepPermohonan))
	if len(got) != 2 || got[0].Status != approval.StepSkipped || got[1].Status != approval.StepWaiting || got[1].HRFallback {
		t.Fatalf("unexpected plan: %+v", got)
	}
}

// BR4: no path ends in an approved request without a decision.
func TestApprovalNeverAutoApproves(t *testing.T) {
	for name, mgr := range map[string]approval.ManagerFunc{
		"no manager":   fakeManagers(nil, nil),
		"self manager": fakeManagers(map[string]string{"emp": "emp"}, nil),
		"has manager":  fakeManagers(map[string]string{"emp": "boss"}, nil),
	} {
		t.Run(name, func(t *testing.T) {
			got := plan(t, mgr, "emp", approval.HRStepOvertime, atasanStep(1))
			waiting := 0
			for _, s := range got {
				if s.Status == approval.StepWaiting {
					waiting++
				}
				if s.Status == approval.StepApproved {
					t.Fatalf("a planned step is never approved: %+v", s)
				}
			}
			if waiting == 0 {
				t.Fatalf("at least one step must wait: %+v", got)
			}
		})
	}
}

// Overtime: the subject is the creator, so the step resolves to the creator's own Atasan.
func TestApprovalCreatorIsAtasan(t *testing.T) {
	mgrs := map[string]string{"creator": "creator-boss", "report": "creator"}
	got := plan(t, fakeManagers(mgrs, nil), "creator", approval.HRStepOvertime, atasanStep(1))
	if got[0].ApproverEmployeeID != "creator-boss" || got[0].Status != approval.StepWaiting {
		t.Fatalf("the step must resolve to the Atasan of the creator: %+v", got[0])
	}
}

// S05: creator and requester differ. The step resolves to the requester's Atasan.
// The creator's Atasan decides nothing.
func TestApprovalSubjectOnBehalf_S05(t *testing.T) {
	mgrs := map[string]string{"requester": "requester-boss", "creator": "creator-boss"}
	var calls []call
	got := plan(t, fakeManagers(mgrs, &calls), "requester", approval.HRStepPermohonan, atasanStep(1))
	step := got[0]
	if step.ApproverEmployeeID != "requester-boss" {
		t.Fatalf("want the Atasan of the requester, got %q", step.ApproverEmployeeID)
	}
	for _, c := range calls {
		if c.employee == "creator" {
			t.Fatal("the creator must never be read")
		}
	}
	if !approval.CanDecide(step, "requester-boss", false) {
		t.Fatal("the Atasan of the requester must decide")
	}
	if approval.CanDecide(step, "creator-boss", false) {
		t.Fatal("the Atasan of the creator must not decide")
	}
	if approval.CanDecide(step, "creator-boss", true) {
		t.Fatal("holding a key must not open an ATASAN step")
	}
	if approval.CanDecide(step, "", true) {
		t.Fatal("an account with no employee must not decide an ATASAN step")
	}
}

func TestApprovalCanDecidePermissionStep(t *testing.T) {
	step := approval.PlannedStep{Order: 2, ApproverKind: approval.KindPermission, ApproverPermission: approval.HRStepPermohonan, Status: approval.StepWaiting}
	if !approval.CanDecide(step, "", true) {
		t.Fatal("a key holder must decide a PERMISSION step")
	}
	if approval.CanDecide(step, "anyone", false) {
		t.Fatal("a caller without the key must not decide")
	}
	step.Status = approval.StepSkipped
	if approval.CanDecide(step, "", true) {
		t.Fatal("only a waiting step can be decided")
	}
}

// s0-F2: an unknown kind is never decided by a key, and a PERMISSION step is.
func TestApprovalCanDecideRefusesUnknownKind(t *testing.T) {
	step := approval.PlannedStep{Order: 1, ApproverKind: approval.ApproverKind("OTHER"), Status: approval.StepWaiting}
	if approval.CanDecide(step, "emp", true) {
		t.Fatal("an unknown kind must not be decided, even with a key")
	}
}

// s0-F1: two ATASAN steps read the Atasan once, also when there is none (found=false is reused).
func TestApprovalAtasanIsReadOncePerPlan(t *testing.T) {
	for name, managers := range map[string]map[string]string{"found": {"emp": "boss"}, "none": {}} {
		var calls []call
		got := plan(t, fakeManagers(managers, &calls), "emp", approval.HRStepPermohonan, atasanStep(1), atasanStep(2))
		if len(calls) != 1 {
			t.Errorf("%s: manager read %d times, want 1", name, len(calls))
		}
		if name == "found" && (len(got) != 2 || got[1].ApproverEmployeeID != "boss") {
			t.Errorf("found: both steps must name the Atasan: %+v", got)
		}
	}
}

func TestApprovalPlanRefusesBadInput(t *testing.T) {
	ctx := context.Background()
	in := approval.PlanInput{Workflow: approval.Workflow{Steps: []approval.Step{atasanStep(1)}}, SubjectEmployeeID: "emp", OnDate: onDate, HRStepKey: approval.HRStepPermohonan}
	mgr := fakeManagers(nil, nil)

	noSubject := in
	noSubject.SubjectEmployeeID = ""
	if _, err := approval.PlanSteps(ctx, mgr, noSubject); !errors.Is(err, approval.ErrNoSubject) {
		t.Fatalf("want ErrNoSubject, got %v", err)
	}
	badKey := in
	badKey.HRStepKey = "calendar:approve"
	if _, err := approval.PlanSteps(ctx, mgr, badKey); !errors.Is(err, approval.ErrUnknownHRStepKey) {
		t.Fatalf("want ErrUnknownHRStepKey, got %v", err)
	}
	empty := in
	empty.Workflow = approval.Workflow{}
	if _, err := approval.PlanSteps(ctx, mgr, empty); !errors.Is(err, approval.ErrNoSteps) {
		t.Fatalf("want ErrNoSteps, got %v", err)
	}
	failing := func(context.Context, string, time.Time) (string, bool, error) {
		return "", false, errors.New("boom")
	}
	if _, err := approval.PlanSteps(ctx, failing, in); err == nil {
		t.Fatal("a reader error must fail the plan, never skip the step")
	}
}

// A plan feeds Advance: a skipped first step never blocks the next waiting step.
func TestAdvanceSkipsPlannedSkippedStep(t *testing.T) {
	got := plan(t, fakeManagers(nil, nil), "emp", approval.HRStepPermohonan, atasanStep(1))
	states := make([]approval.StepState, len(got))
	for i, s := range got {
		states[i] = approval.StepState{Order: s.Order, Status: s.Status}
	}
	res, err := approval.Advance(approval.Input{Steps: states, Order: 2, Decision: approval.DecisionApprove, ActorID: "hr", MakerID: "maker"})
	if err != nil || res.Outcome != approval.OutcomeApproved {
		t.Fatalf("HR approve must end the request: %+v %v", res, err)
	}
}
