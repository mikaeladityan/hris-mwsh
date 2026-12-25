package permohonan

// DB tests of the approval queue read (plan T48, CI probe C5). The requests come from the real submit, so the steps are
// real. The subordinate tree and the overtime source are fakes: the tree has its own test in platform/placement
// (AC26) and the overtime module is another track. Today is Wednesday 2027-01-13; the Atasan of emp1 is "mgr".

import (
	"context"
	"errors"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// fakeOvertime is an approvalinbox source of the kind OVERTIME_ORDER. It cuts rows by the keys of the caller, as the
// overtime module does.
type fakeOvertime struct {
	items []approvalinbox.Item
	calls int
	// countErr, when set, fails CountWaiting.
	countErr error
}

func (f *fakeOvertime) Kind() string { return kindOvertimeOrder }

func (f *fakeOvertime) allowed(c approvalinbox.Caller) bool {
	for _, p := range c.Permissions {
		if p == rbac.OvertimeOrderApprove || p == rbac.OvertimeHrStepApprove {
			return true
		}
	}
	return false
}

func (f *fakeOvertime) ListWaiting(_ context.Context, _ approvalinbox.DBTX, c approvalinbox.Caller, after *approvalinbox.Position, limit int) ([]approvalinbox.Item, error) {
	f.calls++
	if !f.allowed(c) {
		return nil, nil
	}
	var out []approvalinbox.Item
	for _, it := range f.items {
		if after != nil && !after.Precedes(it.Position()) {
			continue
		}
		out = append(out, it)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (f *fakeOvertime) CountWaiting(_ context.Context, _ approvalinbox.DBTX, c approvalinbox.Caller) (int, error) {
	if f.countErr != nil {
		return 0, f.countErr
	}
	if !f.allowed(c) {
		return 0, nil
	}
	return len(f.items), nil
}

func (f *fakeOvertime) Get(context.Context, approvalinbox.DBTX, approvalinbox.Caller, string) (approvalinbox.Detail, error) {
	return approvalinbox.Detail{}, nil
}

func (f *fakeOvertime) Decide(context.Context, approvalinbox.DBTX, approvalinbox.Caller, string, approvalinbox.Decision) (approvalinbox.Detail, error) {
	return approvalinbox.Detail{}, nil
}

func (e *decideEnv) inbox(t *testing.T, user auth.User, in inboxInput) inboxResult {
	t.Helper()
	got, err := e.svc.ListInbox(context.Background(), user, in)
	if err != nil {
		t.Fatalf("inbox: %v", err)
	}
	return got
}

func rowIDs(r inboxResult) []string {
	out := make([]string, len(r.Rows))
	for i, row := range r.Rows {
		out[i] = row.Item.ID
	}
	sort.Strings(out)
	return out
}

func intIs(p *int, want int) bool { return p != nil && *p == want }

// tree makes the fake subordinate tree of one manager.
func (e *decideEnv) tree(manager string, subs ...placement.Subordinate) {
	e.svc.Subordinates = func(_ context.Context, _ placement.DBTX, managerID string, _ time.Time) ([]placement.Subordinate, error) {
		if managerID == manager {
			return subs, nil
		}
		return nil, nil
	}
}

// AC37: the holder of the HR step key alone sees the request whose HR step waits for them, has no team count, and
// does not see a request whose Atasan step waits. A request outside the company list is not in the queue.
func TestInboxHRStepOnly_AC37(t *testing.T) {
	e := newDecideEnv(t)
	atHR := e.hrOnly(t, "k-hr", jan18)
	e.atasan[e.emp1] = "mgr"
	atAtasan := e.submit(t, "k-atasan", jan19)

	hrOnly := auth.User{ID: "acc-hr", Email: "acc-hr@example.test", Perms: []string{hrStepKey, rbac.CompanyAccessAll}}
	got := e.inbox(t, hrOnly, inboxInput{})
	if ids := rowIDs(got); len(ids) != 1 || ids[0] != atHR.ID {
		t.Fatalf("rows %v, want only %s (the HR step); the Atasan step %s stays hidden", ids, atHR.ID, atAtasan.ID)
	}
	if !intIs(got.WaitingCount, 1) || got.TeamCount != nil || got.Partial {
		t.Fatalf("waiting %v team %v partial %v, want 1, nil, false", got.WaitingCount, got.TeamCount, got.Partial)
	}

	// Company Y: no access, no row. The same account with the company on its list sees the row.
	noAccess := auth.User{ID: "acc-hr", Email: "acc-hr@example.test", Perms: []string{hrStepKey}}
	if got := e.inbox(t, noAccess, inboxInput{}); len(got.Rows) != 0 || !intIs(got.WaitingCount, 0) {
		t.Fatalf("without company access: %d rows, count %v", len(got.Rows), got.WaitingCount)
	}
	execSQL(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc-hr', 'co1')`)
	if got := e.inbox(t, noAccess, inboxInput{}); len(got.Rows) != 1 {
		t.Fatalf("with the company on the list: %d rows, want 1", len(got.Rows))
	}
}

// AC37: tab=team needs permohonan:approve. The holder of the HR step key alone gets 403 FORBIDDEN.
func TestInboxTeamTab403_AC37(t *testing.T) {
	e := newDecideEnv(t)
	e.hrOnly(t, "k-hr", jan18)
	hrOnly := auth.User{ID: "acc-hr", Perms: []string{hrStepKey, rbac.CompanyAccessAll}}
	_, err := e.svc.ListInbox(context.Background(), hrOnly, inboxInput{Tab: tabTeam})
	appError(t, err, 403, "FORBIDDEN")
	// A caller without any queue key gets 403 on the tab waiting too.
	_, err = e.svc.ListInbox(context.Background(), auth.User{ID: "acc-emp1", Perms: []string{rbac.CompanyAccessAll}}, inboxInput{})
	appError(t, err, 403, "FORBIDDEN")
}

// AC34: Dimas holds only overtime:order:approve. He sees the overtime items and no permohonan item, and the waiting count
// counts only those. A holder of permohonan:approve only sees no overtime item and the overtime source is not asked.
func TestInboxOvertimeKeyOnly_AC34(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-1", jan18)
	ot := &fakeOvertime{items: []approvalinbox.Item{
		{Kind: kindOvertimeOrder, ID: "ot-1", Reference: "OVT-1", EmployeeID: e.emp1, Title: "Lembur", SubmittedAt: queueNow},
		{Kind: kindOvertimeOrder, ID: "ot-2", Reference: "OVT-2", EmployeeID: e.emp1, Title: "Lembur", SubmittedAt: queueNow.Add(-time.Hour)},
	}}
	e.svc.Inbox = approvalinbox.NewRegistry()
	if err := e.svc.Inbox.Register(ot); err != nil {
		t.Fatal(err)
	}

	// The account is the Atasan named on the step (acc-mgr), so only the missing permohonan:approve hides the request.
	overtimeOnly := auth.User{ID: e.mgr.ID, Email: e.mgr.Email, Perms: []string{rbac.OvertimeOrderApprove, rbac.CompanyAccessAll}}
	got := e.inbox(t, overtimeOnly, inboxInput{})
	wantOvertime := []string{"ot-1", "ot-2"}
	if ids := rowIDs(got); !slices.Equal(ids, wantOvertime) || got.Rows[0].Item.Kind != kindOvertimeOrder || !intIs(got.WaitingCount, 2) || got.TeamCount != nil {
		t.Fatalf("rows %v, waiting %v, team %v: want the 2 overtime items only, not %s", ids, got.WaitingCount, got.TeamCount, req.ID)
	}
	var wantName string
	if err := e.pool.QueryRow(context.Background(), `SELECT full_name FROM employees WHERE id = $1`, e.emp1).Scan(&wantName); err != nil {
		t.Fatal(err)
	}
	for _, r := range got.Rows {
		if wantName == "" || r.EmployeeName != wantName {
			t.Fatalf("overtime row %s has the employee name %q, want %q (T48, ui.md employee_name)", r.Item.ID, r.EmployeeName, wantName)
		}
	}

	// The same account with permohonan:approve sees the request next to the overtime items.
	both := auth.User{ID: e.mgr.ID, Email: e.mgr.Email, Perms: []string{rbac.PermohonanApprove, rbac.OvertimeOrderApprove, rbac.CompanyAccessAll}}
	if ids := rowIDs(e.inbox(t, both, inboxInput{})); !slices.Contains(ids, req.ID) || len(ids) != 3 {
		t.Fatalf("with permohonan:approve the rows are %v, want the request %s and the 2 overtime items", ids, req.ID)
	}

	ot.calls = 0
	atasan := e.inbox(t, e.mgr, inboxInput{})
	if ids := rowIDs(atasan); len(ids) != 1 || ids[0] != req.ID || !intIs(atasan.WaitingCount, 1) || ot.calls != 0 {
		t.Fatalf("Atasan rows %v, waiting %v, overtime calls %d: want the request only and no overtime call", ids, atasan.WaitingCount, ot.calls)
	}
}

// AC20, BR20: Ragel is the Atasan of Reffy (mgr), who is the Atasan of Dimas (emp1). The tab team shows both requests with
// their level. Tara (emp2) is outside the tree and does not show. team_count counts the tree.
func TestInboxAtasanTree_AC20(t *testing.T) {
	e := newDecideEnv(t)
	execSQL(t, e.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('ragel', 'PMH202601011004', 'co1', 'acc-hr2', 'ACTIVE', 'Ragel', '2026-01-01', now())`)
	e.tree("ragel", placement.Subordinate{EmployeeID: "mgr", Depth: 1}, placement.Subordinate{EmployeeID: e.emp1, Depth: 2})
	f := e.fixture
	reffy := f.request(t, e.q, "mgr", store.PermohonanKindTIMEOFF, "")
	dimas := f.request(t, e.q, e.emp1, store.PermohonanKindTIMEOFF, "")
	tara := f.request(t, e.q, e.emp2, store.PermohonanKindTIMEOFF, "")

	ragel := auth.User{ID: "acc-hr2", Perms: []string{rbac.PermohonanApprove, rbac.CompanyAccessAll}}
	got := e.inbox(t, ragel, inboxInput{Tab: tabTeam})
	levels := map[string]string{}
	for _, r := range got.Rows {
		levels[r.Item.ID] = *r.Level
	}
	if len(got.Rows) != 2 || levels[reffy.ID] != "DIRECT" || levels[dimas.ID] != "INDIRECT" || levels[tara.ID] != "" {
		t.Fatalf("levels %v, want Reffy DIRECT, Dimas INDIRECT, no Tara", levels)
	}
	if !intIs(got.TeamCount, 2) || !intIs(got.Total, 2) {
		t.Fatalf("team count %v total %v, want 2 and 2", got.TeamCount, got.Total)
	}
	// A filter changes the page but not the tab count.
	filtered := e.inbox(t, ragel, inboxInput{Tab: tabTeam, EmployeeID: e.emp1})
	if len(filtered.Rows) != 1 || !intIs(filtered.TeamCount, 2) || !intIs(filtered.Total, 1) {
		t.Fatalf("filtered: %d rows, team %v, total %v", len(filtered.Rows), filtered.TeamCount, filtered.Total)
	}
	// Company Y: a request of a company outside the list does not show.
	noAccess := auth.User{ID: "acc-hr2", Perms: []string{rbac.PermohonanApprove}}
	got = e.inbox(t, noAccess, inboxInput{Tab: tabTeam})
	if len(got.Rows) != 0 || !intIs(got.TeamCount, 0) || !intIs(got.Total, 0) {
		t.Fatalf("without company access: %d rows, team count %v, total %v, want 0, 0, 0", len(got.Rows), got.TeamCount, got.Total)
	}
}

// T48, AC36: the team page loads, then CountWaiting of the overtime source fails. The response is partial: waiting_count
// is nil, the failed source is named, there is no next cursor, and the team rows stay.
func TestInboxTeamWaitingCountFails_AC36(t *testing.T) {
	e := newDecideEnv(t)
	execSQL(t, e.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('ragel', 'PMH202601011004', 'co1', 'acc-hr2', 'ACTIVE', 'Ragel', '2026-01-01', now())`)
	e.tree("ragel", placement.Subordinate{EmployeeID: "mgr", Depth: 1}, placement.Subordinate{EmployeeID: e.emp1, Depth: 2})
	e.fixture.request(t, e.q, "mgr", store.PermohonanKindTIMEOFF, "")
	e.fixture.request(t, e.q, e.emp1, store.PermohonanKindTIMEOFF, "")
	ot := &fakeOvertime{countErr: errors.New("overtime count down")}
	e.svc.Inbox = approvalinbox.NewRegistry()
	if err := e.svc.Inbox.Register(ot); err != nil {
		t.Fatal(err)
	}

	ragel := auth.User{ID: "acc-hr2", Perms: []string{rbac.PermohonanApprove, rbac.OvertimeOrderApprove, rbac.CompanyAccessAll}}
	got := e.inbox(t, ragel, inboxInput{Tab: tabTeam, Take: 1})
	if len(got.Rows) != 1 || got.WaitingCount != nil || !got.Partial || got.NextCursor != "" {
		t.Fatalf("rows %d, waiting %v, partial %v, next %q: want 1, nil, true, empty", len(got.Rows), got.WaitingCount, got.Partial, got.NextCursor)
	}
	if !slices.Equal(got.Failed, []string{"overtime"}) {
		t.Fatalf("failed sources %v, want [overtime]", got.Failed)
	}
	if !intIs(got.TeamCount, 2) {
		t.Fatalf("team count %v, want 2", got.TeamCount)
	}
}

// AC25, BR3: the step of Dimas names Reffy (mgr). Ragel, the Atasan of Reffy, does not see it on the tab waiting; Reffy
// does. After the Atasan of Dimas changes, the stored step still names Reffy: the tree of today does not move it.
func TestInboxAtasanStepResolvesAtSubmit_AC25(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-1", jan18)
	execSQL(t, e.pool, `INSERT INTO employees (id, employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ('ragel', 'PMH202601011004', 'co1', 'acc-hr2', 'ACTIVE', 'Ragel', '2026-01-01', now())`)
	e.tree("ragel", placement.Subordinate{EmployeeID: "mgr", Depth: 1}, placement.Subordinate{EmployeeID: e.emp1, Depth: 2})
	ragel := auth.User{ID: "acc-hr2", Perms: []string{rbac.PermohonanApprove, rbac.CompanyAccessAll}}
	if got := e.inbox(t, ragel, inboxInput{}); len(got.Rows) != 0 || !intIs(got.WaitingCount, 0) {
		t.Fatalf("Ragel sees %v on the tab waiting, want none", rowIDs(got))
	}
	e.atasan[e.emp1] = "ragel" // the Atasan changes after the submit
	if got := e.inbox(t, e.mgr, inboxInput{}); len(got.Rows) != 1 || got.Rows[0].Item.ID != req.ID || *got.Rows[0].Status != "PENDING" {
		t.Fatalf("Reffy sees %v, want %s", rowIDs(got), req.ID)
	}
	if got := e.inbox(t, ragel, inboxInput{}); len(got.Rows) != 0 {
		t.Fatalf("after the change Ragel sees %v, want none", rowIDs(got))
	}
}

// AC31: the step names Ragel and Ragel lost the company access. The row leaves the list and the count; with the company
// on the list it is back.
func TestInboxLostAccess404_AC31(t *testing.T) {
	e := newDecideEnv(t)
	req := e.submit(t, "k-1", jan18)
	lost := auth.User{ID: "acc-mgr", Perms: []string{rbac.PermohonanApprove}}
	if got := e.inbox(t, lost, inboxInput{}); len(got.Rows) != 0 || !intIs(got.WaitingCount, 0) {
		t.Fatalf("without access: rows %v, count %v", rowIDs(got), got.WaitingCount)
	}
	execSQL(t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ('acc-mgr', 'co1')`)
	if got := e.inbox(t, lost, inboxInput{}); len(got.Rows) != 1 || got.Rows[0].Item.ID != req.ID || !intIs(got.WaitingCount, 1) {
		t.Fatalf("with access: rows %v, count %v", rowIDs(got), got.WaitingCount)
	}
}

// BR5: the requester never sees the own request in the waiting tab, also with the HR step key.
func TestInboxHidesOwnRequest_BR5(t *testing.T) {
	e := newDecideEnv(t)
	e.hrOnly(t, "k-hr", jan18)
	self := auth.User{ID: "acc-emp1", Perms: []string{hrStepKey, rbac.CompanyAccessAll}}
	if got := e.inbox(t, self, inboxInput{}); len(got.Rows) != 0 || !intIs(got.WaitingCount, 0) {
		t.Fatalf("the requester sees %v", rowIDs(got))
	}
}

// AC36 on the real SQL: three requests of one instant sort by id, a page of 2 gives a cursor, and the cursor returns the
// third. A cursor that names the source OVERTIME_ORDER keeps the rows of the same instant (the source sorts after it).
func TestInboxCursorTieSQL_AC36(t *testing.T) {
	e := newDecideEnv(t)
	for i, d := range []time.Time{jan18, jan19, day(2027, time.January, 20)} {
		e.submit(t, "k-"+string(rune('a'+i)), d)
	}
	execSQL(t, e.pool, `UPDATE permohonan_requests SET submitted_at = '2027-01-13T09:00:00Z'`)

	first := e.inbox(t, e.mgr, inboxInput{Take: 2})
	if len(first.Rows) != 2 || first.NextCursor == "" || first.Rows[0].Item.ID >= first.Rows[1].Item.ID || !intIs(first.Total, 3) {
		t.Fatalf("first page: %v next %q total %v", rowIDs(first), first.NextCursor, first.Total)
	}
	second := e.inbox(t, e.mgr, inboxInput{Take: 2, Cursor: first.NextCursor})
	if len(second.Rows) != 1 || second.Rows[0].Item.ID <= first.Rows[1].Item.ID || second.NextCursor != "" || second.Page != nil {
		t.Fatalf("second page: %v next %q", rowIDs(second), second.NextCursor)
	}

	after := encodeCursor(approvalinbox.Position{SubmittedAt: time.Date(2027, time.January, 13, 9, 0, 0, 0, time.UTC), Source: kindOvertimeOrder, ID: "zzz"})
	all := e.inbox(t, e.mgr, inboxInput{Take: 10, Cursor: after})
	if len(all.Rows) != 3 {
		t.Fatalf("a cursor of OVERTIME_ORDER at the same instant returned %d rows, want 3", len(all.Rows))
	}
}
