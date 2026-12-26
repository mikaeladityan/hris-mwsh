package overtime

import "testing"

// BR17, AC20: the production notifier writes one notice for the Atasan of the first step in the transaction of the create.
// The creator and the employee get none. The decision of the Atasan adds no second notice for the Atasan. The notice of a
// step change is openNextStep, which shares stepApprovers with the notifier.
func TestOrderNotifierTellsFirstApprover_BR17(t *testing.T) {
	e := newLifeEnv(t)
	e.svc.notifier = NewOrderNotifier()
	// An Atasan without the company of the order in scope gets no notice (S05), so the Atasan holds the company here.
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, e.bossAcc, e.company)

	created := e.mustCreate(e.request(sat, "10:00", "14:00", "COMP_LEAVE"))
	id := created.Order.ID
	if n := e.notices(e.bossAcc, titleApprovalWaiting); n != 1 {
		t.Fatalf("the Atasan has %d notices, want 1", n)
	}
	if n := e.notices(e.leadAcc, titleApprovalWaiting) + e.notices(e.empAcc, titleApprovalWaiting); n != 0 {
		t.Fatalf("the creator and the employee have %d notices, want 0", n)
	}
	if n := e.notices(e.sintaAcc, titleApprovalWaiting); n != 0 {
		t.Fatalf("HR has %d notices before the HR step opens, want 0", n)
	}

	e.approve(e.dimasCaller(), id, 1)
	if n := e.notices(e.bossAcc, titleApprovalWaiting); n != 1 {
		t.Fatalf("a decision wrote another notice for the Atasan: %d", n)
	}
}

// A create through a service with no notifier writes no notice (the test fixtures rely on it).
func TestOrderCreateWithoutNotifierWritesNoNotice(t *testing.T) {
	e := newLifeEnv(t)
	e.mustCreate(e.request(tue, "18:00", "22:00", ""))
	if n := e.allNotices(); n != 0 {
		t.Fatalf("notices = %d, want 0", n)
	}
}
