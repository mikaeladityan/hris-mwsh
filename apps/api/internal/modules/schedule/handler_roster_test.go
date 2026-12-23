package schedule_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	apiRosters   = "/api/app/schedule/rosters"
	apiCycles    = "/api/app/schedule/cycles"
	apiStartDate = "/api/app/schedule/lookups/start-date"
	zeroID       = "00000000-0000-4000-8000-000000000001"
)

// tokenFor returns an access token of the seeded account with the keys.
func (e *httpEnv) tokenFor(account string, perms ...string) string {
	e.t.Helper()
	e.seq++
	family := fmt.Sprintf("fam-for-%d", e.seq)
	dbtest.SeedRefreshToken(e.t, e.pool, "rt-"+family, account, family, time.Hour, false)
	tok, err := e.tokens.EncryptAccess(
		auth.AccessClaims{Sub: account, Role: "r", Perms: perms, Email: account + "@example.test", Fid: family},
		auth.IssueOptions{IssuedAt: time.Now().Add(-time.Minute)},
	)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

// allKeys is a token that holds every key of the module and the whole company access list.
func (e *httpEnv) allKeys() string {
	return e.token(rbac.ScheduleRead, rbac.ScheduleManage, rbac.ScheduleRosterManage, rbac.ScheduleRosterApprove, rbac.ScheduleRosterLock, rbac.CompanyAccessAll)
}

// httpRosterEnv is a location with the shifts I and X, one placed employee, and the DRAFT roster of 2027-03-08.
func httpRosterEnv(t *testing.T) (*httpEnv, string, string) {
	t.Helper()
	e := newHTTPEnv(t)
	e.rosterSettings("")
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"), shift("X", "10:00", "19:00"))
	emp := e.employee(e.company, e.location, "ACTIVE")
	// The board answer holds the Divisi of each employee, and the response validator wants a GUID for its id. The
	// employee helper placed the employee in "div"; the key of the division cascades to the placement.
	e.exec(`UPDATE divisions SET id = '5a1f0c3e-0000-4000-8000-000000000001' WHERE id = 'div'`)
	return e, e.mustRoster(e.location, "2027-03-08"), emp
}

func (e *httpEnv) activityCount() int { return e.count(`SELECT count(*) FROM logging_activities`) }

// rosterRoutes lists every roster and Siklus route with the key that it needs (S01).
func rosterRoutes() []struct{ method, path, key string } {
	r := apiRosters + "/" + zeroID
	c := apiCycles + "/" + zeroID
	return []struct{ method, path, key string }{
		{"GET", apiRosters, rbac.ScheduleRead},
		{"POST", apiRosters, rbac.ScheduleRosterManage},
		{"GET", apiRosters + "/board", rbac.ScheduleRead},
		{"POST", apiRosters + "/bulk-fill", rbac.ScheduleRosterManage},
		{"GET", r, rbac.ScheduleRead},
		{"PUT", r + "/entries", rbac.ScheduleRosterManage},
		{"POST", r + "/copy-previous", rbac.ScheduleRosterManage},
		{"GET", r + "/candidates", rbac.ScheduleRosterManage},
		{"POST", r + "/submit", rbac.ScheduleRosterManage},
		{"POST", r + "/return", rbac.ScheduleRosterApprove},
		{"POST", r + "/approve", rbac.ScheduleRosterApprove},
		{"POST", r + "/lock", rbac.ScheduleRosterLock},
		{"POST", r + "/revisions", rbac.ScheduleRosterLock},
		{"POST", r + "/corrections", rbac.ScheduleRosterLock},
		{"GET", apiCycles, rbac.ScheduleRead},
		{"POST", apiCycles, rbac.ScheduleRosterManage},
		{"GET", c, rbac.ScheduleRead},
		{"PUT", c, rbac.ScheduleRosterManage},
		{"PATCH", c, rbac.ScheduleRosterManage},
	}
}

// T19, S01: every roster and Siklus route answers 401 without a token and 403 with every other key of the module but
// not its own. A holder of the key passes the chain (the answer is neither 401 nor 403).
func TestRosterRoutesChain(t *testing.T) {
	e := newHTTPEnv(t)
	all := []string{rbac.ScheduleRead, rbac.ScheduleManage, rbac.ScheduleRosterManage, rbac.ScheduleRosterApprove, rbac.ScheduleRosterLock}
	none := e.token()
	for _, r := range rosterRoutes() {
		if rec := e.send(r.method, r.path, "", `{}`); rec.Code != http.StatusUnauthorized {
			t.Errorf("no token: %s %s = %d, want 401", r.method, r.path, rec.Code)
		}
		if rec := e.send(r.method, r.path, none, `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("no key: %s %s = %d, want 403", r.method, r.path, rec.Code)
		}
		others := slices.DeleteFunc(slices.Clone(all), func(k string) bool { return k == r.key })
		if rec := e.send(r.method, r.path, e.token(others...), `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("other keys: %s %s = %d, want 403", r.method, r.path, rec.Code)
		}
		if rec := e.send(r.method, r.path, e.token(r.key), `{}`); rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
			t.Errorf("own key: %s %s = %d, want the chain to pass", r.method, r.path, rec.Code)
		}
	}
}

// BR55, AC156: the start-date lookup needs a session but no key.
func TestStartDateLookupNeedsNoKey(t *testing.T) {
	e := newHTTPEnv(t)
	if rec := e.do("GET", apiStartDate, "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", rec.Code)
	}
	out := decode[contract.ResponseScheduleStartDate](t, e.do("GET", apiStartDate, e.token(), nil), 200)
	if out.OwnLocationId != nil || out.OwnLocationName != nil || out.EarliestValidFrom != nil {
		t.Fatalf("an account with no employee got %+v, want all null", out)
	}
}

// AC24 (HTTP): approve and lock of a DRAFT answer 409 and the status stays DRAFT. Then each transition answers 200 with
// the new status and writes one activity row: submit, return, approve, lock.
func TestRosterTransitionsOverHTTP(t *testing.T) {
	e, roster, emp := httpRosterEnv(t)
	e.quietAll()
	saved := e.mustSave(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	tok := e.allKeys()
	path := apiRosters + "/" + roster

	for _, step := range []string{"approve", "lock"} {
		rec := e.do("POST", path+"/"+step, tok, nil)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "INVALID_STATE") {
			t.Fatalf("%s of a DRAFT = %d %s, want 409 INVALID_STATE", step, rec.Code, rec.Body.String())
		}
		if got := e.status(roster); got != "DRAFT" {
			t.Fatalf("status after %s = %s, want DRAFT", step, got)
		}
	}

	step := func(name string, body any, want contract.ScheduleRosterStatus) contract.ResponseScheduleRosterState {
		t.Helper()
		before := e.activityCount()
		out := decode[contract.ResponseScheduleRosterState](t, e.do("POST", path+"/"+name, tok, body), 200)
		if out.Id != roster || out.Status != want || string(out.Status) != e.status(roster) {
			t.Fatalf("%s = %+v, stored %s, want %s", name, out, e.status(roster), want)
		}
		if after := e.activityCount(); after != before+1 {
			t.Fatalf("%s wrote %d activity rows, want 1", name, after-before)
		}
		return out
	}
	submitted := step("submit", contract.RequestScheduleRosterSubmit{RowVersion: saved.RowVersion, WarnReasons: []contract.ScheduleWarnReason{}}, contract.ScheduleRosterStatusSUBMITTED)
	step("return", contract.RequestScheduleRosterReturn{Reason: "Perlu perbaikan"}, contract.ScheduleRosterStatusDRAFT)
	_ = submitted
	again := decode[contract.ResponseScheduleRoster](t, e.do("GET", path, tok, nil), 200)
	step("submit", contract.RequestScheduleRosterSubmit{RowVersion: again.RowVersion, WarnReasons: []contract.ScheduleWarnReason{}}, contract.ScheduleRosterStatusSUBMITTED)
	step("approve", nil, contract.ScheduleRosterStatusAPPROVED)
	step("lock", nil, contract.ScheduleRosterStatusLOCKED)
}

// AC26, AB6, AB22: no route edits or deletes an entry, and no route chains submit, approve, and lock.
func TestRosterHasNoEditDeletePublishRoute(t *testing.T) {
	e, roster, _ := httpRosterEnv(t)
	tok := e.allKeys()
	path := apiRosters + "/" + roster
	for _, r := range []struct{ method, path string }{
		{"PATCH", path + "/entries"}, {"DELETE", path + "/entries"}, {"PATCH", path + "/entries/" + zeroID}, {"DELETE", path + "/entries/" + zeroID},
		{"PUT", path + "/entries/" + zeroID}, {"DELETE", path}, {"PATCH", path}, {"PUT", path},
		{"POST", path + "/publish"}, {"POST", path + "/submit-approve-lock"}, {"POST", path + "/approve-lock"},
		{"DELETE", apiCycles + "/" + zeroID},
	} {
		if rec := e.send(r.method, r.path, tok, `{}`); rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, want 404 or 405", r.method, r.path, rec.Code)
		}
	}
	doc, err := contract.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for p := range doc.Paths.Map() {
		if strings.Contains(p, "/rosters/") && (strings.Contains(p, "publish") || strings.Contains(p, "entries/{")) {
			t.Errorf("the spec holds the path %s", p)
		}
	}
}

// otherLocation inserts a location of the company with the time zone.
func (e *httpEnv) otherLocation(company, code, zone string) string {
	e.t.Helper()
	return e.str(`INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		SELECT $1, $2, $2, location_type_id, $3, now() FROM locations WHERE id = $4 RETURNING id`, company, code, zone, e.location)
}

// AC30, AB4: an actor that covers company A only gets 404 for the roster of company B, and the lists leave it out.
func TestRosterCompanyScope(t *testing.T) {
	e, rosterA, _ := httpRosterEnv(t)
	locB := e.otherLocation(e.other, "LB", "Asia/Jakarta")
	rosterB := e.mustRoster(locB, "2027-03-08")
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.company)
	tok := e.token(rbac.ScheduleRead, rbac.ScheduleManage, rbac.ScheduleRosterManage)

	b := apiRosters + "/" + rosterB
	for _, r := range []struct{ method, path string }{
		{"GET", b}, {"GET", b + "?revision=1"}, {"GET", b + "/candidates"}, {"GET", apiRosters + "/board?location_id=" + locB + "&period_start=2027-03-08"},
	} {
		if rec := e.do(r.method, r.path, tok, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", r.method, r.path, rec.Code)
		}
	}
	for _, r := range []struct {
		path string
		body any
	}{
		{b + "/entries", contract.RequestScheduleEntriesSave{IdempotencyKey: key(), RowVersion: 1, Entries: []contract.ScheduleEntryInput{}}},
		{b + "/submit", contract.RequestScheduleRosterSubmit{RowVersion: 1, WarnReasons: []contract.ScheduleWarnReason{}}},
		{apiRosters, contract.RequestScheduleRosterCreate{IdempotencyKey: key(), LocationId: locB, PeriodStart: date("2027-03-15")}},
	} {
		if rec := e.do(map[bool]string{true: "PUT", false: "POST"}[strings.HasSuffix(r.path, "/entries")], r.path, tok, r.body); rec.Code != http.StatusNotFound {
			t.Errorf("write %s = %d, want 404", r.path, rec.Code)
		}
	}
	list := decode[contract.ResponseScheduleRosterList](t, e.do("GET", apiRosters, tok, nil), 200)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != rosterA {
		t.Fatalf("roster list = %+v, want the roster of company A only", list)
	}
}

// AC43, AB5: a Store Head placed at L1 gets 404 for the roster of L2 (same company), reads and writes the roster of L1,
// and the list holds L1 only.
func TestStoreHeadOwnLocationOnly(t *testing.T) {
	e, roster1, head := httpRosterEnv(t)
	loc2 := e.secondLocation()
	roster2 := e.mustRoster(loc2, "2027-03-08")
	tok := e.tokenFor(e.accountOf(head), rbac.ScheduleRead, rbac.ScheduleRosterManage, rbac.CompanyAccessAll)

	two := apiRosters + "/" + roster2
	if rec := e.do("GET", two, tok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("read of L2 = %d, want 404", rec.Code)
	}
	if rec := e.do("PUT", two+"/entries", tok, contract.RequestScheduleEntriesSave{IdempotencyKey: key(), RowVersion: 1, Entries: []contract.ScheduleEntryInput{}}); rec.Code != http.StatusNotFound {
		t.Errorf("write of L2 = %d, want 404", rec.Code)
	}
	if rec := e.do("GET", apiRosters+"/board?location_id="+loc2+"&period_start=2027-03-08", tok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("board of L2 = %d, want 404", rec.Code)
	}
	if rec := e.do("POST", two+"/submit", tok, contract.RequestScheduleRosterSubmit{RowVersion: 1, WarnReasons: []contract.ScheduleWarnReason{}}); rec.Code != http.StatusNotFound {
		t.Errorf("submit of L2 = %d, want 404", rec.Code)
	}
	one := apiRosters + "/" + roster1
	decode[contract.ResponseScheduleRoster](t, e.do("GET", one, tok, nil), 200)
	put := contract.RequestScheduleEntriesSave{IdempotencyKey: key(), RowVersion: 1, Entries: []contract.ScheduleEntryInput{ent(head, "2027-03-09", ptr("I"))}}
	decode[contract.ResponseScheduleEntriesSaved](t, e.do("PUT", one+"/entries", tok, put), 200)
	list := decode[contract.ResponseScheduleRosterList](t, e.do("GET", apiRosters, tok, nil), 200)
	if list.Total != 1 || list.Items[0].Id != roster1 {
		t.Fatalf("list = %+v, want the roster of L1 only", list)
	}
}

// AC44: an account that owns no employee and holds schedule:roster:manage lists nothing and gets 404 for each roster
// and each write.
func TestAccountWithoutEmployeeGets404(t *testing.T) {
	e, roster, _ := httpRosterEnv(t)
	tok := e.token(rbac.ScheduleRead, rbac.ScheduleRosterManage, rbac.CompanyAccessAll)
	one := apiRosters + "/" + roster

	if list := decode[contract.ResponseScheduleRosterList](t, e.do("GET", apiRosters, tok, nil), 200); list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("list = %+v, want empty", list)
	}
	if rec := e.do("GET", one, tok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("read = %d, want 404", rec.Code)
	}
	if rec := e.do("PUT", one+"/entries", tok, contract.RequestScheduleEntriesSave{IdempotencyKey: key(), RowVersion: 1, Entries: []contract.ScheduleEntryInput{}}); rec.Code != http.StatusNotFound {
		t.Errorf("save = %d, want 404", rec.Code)
	}
	if rec := e.do("POST", apiRosters, tok, contract.RequestScheduleRosterCreate{IdempotencyKey: key(), LocationId: e.location, PeriodStart: date("2027-03-15")}); rec.Code != http.StatusNotFound {
		t.Errorf("create = %d, want 404", rec.Code)
	}
}

// AC118, AC16, AC57 (HTTP): the board of a period with no roster writes nothing; the create with copy_previous answers
// 201 with the skipped list; a second create answers 409 ROSTER_EXISTS.
func TestBoardCreateAndCopyOverHTTP(t *testing.T) {
	e, roster, emp := httpRosterEnv(t)
	e.mustSave(roster, 1, ent(emp, "2027-03-09", ptr("I")))
	tok := e.allKeys()

	before := e.count(`SELECT count(*) FROM schedule_rosters`)
	board := decode[contract.ResponseScheduleBoard](t, e.do("GET", apiRosters+"/board?location_id="+e.location+"&period_start=2027-03-15", tok, nil), 200)
	if board.Id != nil || len(board.Employees) != 1 || e.count(`SELECT count(*) FROM schedule_rosters`) != before {
		t.Fatalf("blank board = %+v, rosters %d -> %d", board.Id, before, e.count(`SELECT count(*) FROM schedule_rosters`))
	}
	copyPrevious := true
	body := contract.RequestScheduleRosterCreate{IdempotencyKey: key(), LocationId: e.location, PeriodStart: date("2027-03-15"), CopyPrevious: &copyPrevious}
	created := decode[contract.ResponseScheduleRoster](t, e.do("POST", apiRosters, tok, body), 201)
	if created.Skipped == nil || len(created.Entries) != 1 {
		t.Fatalf("created roster: skipped %v, entries %d, want an empty skipped list and 1 entry", created.Skipped, len(created.Entries))
	}
	body.IdempotencyKey = key()
	if rec := e.do("POST", apiRosters, tok, body); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ROSTER_EXISTS") {
		t.Fatalf("second create = %d %s, want 409 ROSTER_EXISTS", rec.Code, rec.Body.String())
	}
	board = decode[contract.ResponseScheduleBoard](t, e.do("GET", apiRosters+"/board?location_id="+e.location+"&period_start=2027-03-15", tok, nil), 200)
	if board.Id == nil || *board.Id != created.Id {
		t.Fatalf("board after the create = %v, want %s", board.Id, created.Id)
	}
	// Candidates and copy-previous answer the wire shape.
	decode[contract.ResponseScheduleEmployeeCandidateList](t, e.do("GET", apiRosters+"/"+created.Id+"/candidates?take=5", tok, nil), 200)
	from := date("2027-03-08")
	copied := decode[contract.ResponseScheduleRoster](t, e.do("POST", apiRosters+"/"+created.Id+"/copy-previous", tok,
		contract.RequestScheduleRosterCopyPrevious{RowVersion: created.RowVersion, SourcePeriodStart: &from}), 200)
	if copied.Skipped == nil {
		t.Fatal("copy-previous answered no skipped list")
	}
}

// The list filters by status and the total feeds the sidebar count (BR55, AC122): take = 1 still gives the total.
func TestRosterListStatusTotal(t *testing.T) {
	e, _, _ := httpRosterEnv(t)
	e.mustRoster(e.location, "2027-03-15")
	e.mustRoster(e.location, "2027-03-22")
	e.exec(`UPDATE schedule_rosters SET status = 'SUBMITTED' WHERE period_start >= '2027-03-15'`)
	tok := e.allKeys()
	list := decode[contract.ResponseScheduleRosterList](t, e.do("GET", apiRosters+"?status=SUBMITTED&take=1", tok, nil), 200)
	if list.Total != 2 || len(list.Items) != 1 {
		t.Fatalf("SUBMITTED list total = %d items %d, want 2 and 1", list.Total, len(list.Items))
	}
	if list.Query["status"] != "SUBMITTED" {
		t.Fatalf("query echo = %v", list.Query)
	}
	ranged := decode[contract.ResponseScheduleRosterList](t, e.do("GET", apiRosters+"?period_from=2027-03-15&period_to=2027-03-15", tok, nil), 200)
	if ranged.Total != 1 {
		t.Fatalf("range list total = %d, want 1", ranged.Total)
	}
}

// BR16: a revision and a correction over HTTP, and the revision parameter of the read.
func TestRevisionAndCorrectionOverHTTP(t *testing.T) {
	e, _, emp := httpRosterEnv(t)
	locked := e.lockedRoster("2027-03-08", ent(emp, "2027-03-09", ptr("I")))
	tok := e.allKeys()
	path := apiRosters + "/" + locked

	corrected := decode[contract.ResponseScheduleRosterState](t, e.do("POST", path+"/corrections", tok, contract.RequestScheduleRosterCorrection{
		IdempotencyKey: key(), EmployeeId: emp, WorkDate: date("2027-03-09"), Reason: "Tukar shift",
		Value: contract.ScheduleCellValue{Kind: contract.ScheduleCellKindSHIFT, ShiftCode: ptr("X")},
	}), 201)
	if corrected.RevisionNo != 2 || corrected.Status != contract.ScheduleRosterStatusLOCKED {
		t.Fatalf("correction = %+v, want revision 2 LOCKED", corrected)
	}
	revised := decode[contract.ResponseScheduleRosterState](t, e.do("POST", apiRosters+"/"+corrected.Id+"/revisions", tok,
		contract.RequestScheduleRosterRevision{IdempotencyKey: key()}), 201)
	if revised.RevisionNo != 3 || revised.Status != contract.ScheduleRosterStatusDRAFT {
		t.Fatalf("revision = %+v, want revision 3 DRAFT", revised)
	}
	for n, wantKind := range map[int]contract.ScheduleRevisionKind{1: contract.NORMAL, 2: contract.CORRECTION} {
		got := decode[contract.ResponseScheduleRoster](t, e.do("GET", fmt.Sprintf("%s?revision=%d", path, n), tok, nil), 200)
		if got.RevisionNo != n || got.RevisionKind != wantKind {
			t.Errorf("revision %d read = %d %s, want %s", n, got.RevisionNo, got.RevisionKind, wantKind)
		}
	}
	if rec := e.do("GET", path+"?revision=9", tok, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown revision = %d, want 404", rec.Code)
	}
}

// BR36, AC75 (HTTP): a dry run answers 200 and writes nothing; the real request answers 201.
func TestBulkFillOverHTTP(t *testing.T) {
	e := newHTTPEnv(t)
	e.rosterSettings("")
	e.intSetting(keyBulkMaxPeriods, 13)
	e.shiftPatternFor(e.location, "Toko", shift("I", "07:00", "15:00"), shift("X", "10:00", "19:00"))
	team := e.members(2)
	tok := e.allKeys()

	in := valueFill(e.fillBase("2027-03-08", "2027-03-15"), team, weekdays(1), shiftValue("I"))
	in.DryRun = true
	dry := decode[contract.ResponseScheduleBulkFill](t, e.do("POST", apiRosters+"/bulk-fill", tok, in), 200)
	if !dry.DryRun || dry.RostersToCreate != 2 || e.entryCount() != 0 || dry.ScopeVersions == nil {
		t.Fatalf("dry run = %+v, entries %d", dry, e.entryCount())
	}
	in.DryRun, in.IdempotencyKey, in.ScopeVersions = false, key(), dry.ScopeVersions
	done := decode[contract.ResponseScheduleBulkFill](t, e.do("POST", apiRosters+"/bulk-fill", tok, in), 201)
	if done.DryRun || len(done.RosterIds) != 2 || e.entryCount() != 4 {
		t.Fatalf("real fill = %+v, entries %d, want 2 rosters and 4 entries", done, e.entryCount())
	}
}

// AC112, AC113, AC129 (HTTP): the Siklus routes answer the wire shape; a read key reads and cannot write; a team lead
// gets 404 for a Siklus of another location, and the list leaves it out.
func TestCycleRoutes(t *testing.T) {
	e := newHTTPEnv(t)
	e.intSetting(keyCycleMaxWeeks, 8)
	team := e.members(1)
	tok := e.allKeys()
	wfo := contract.WFO
	cells := []contract.ScheduleCycleCell{{EmployeeId: team[0], DayNo: 1, WorkMode: &wfo}}

	created := decode[contract.ResponseScheduleCycle](t, e.do("POST", apiCycles, tok, contract.RequestScheduleCycleCreate{
		IdempotencyKey: key(), LocationId: e.location, Name: "Tim A", Weeks: 1, AnchorDate: date("2026-12-21"), Members: team, Cells: cells,
	}), 201)
	path := apiCycles + "/" + created.Id
	decode[contract.ResponseScheduleCycle](t, e.do("GET", path, tok, nil), 200)
	replaced := decode[contract.ResponseScheduleCycle](t, e.do("PUT", path, tok, replaceOf(created, cells)), 200)
	if replaced.RowVersion == created.RowVersion {
		t.Fatalf("a replace kept the row version %d", replaced.RowVersion)
	}
	off := decode[contract.ResponseScheduleCycle](t, e.do("PATCH", path, tok, contract.RequestScheduleCycleUpdate{Active: false}), 200)
	if off.Active {
		t.Fatal("the Siklus is still active after PATCH active=false")
	}
	if list := decode[contract.ResponseScheduleCycleList](t, e.do("GET", apiCycles+"?active=false", tok, nil), 200); list.Total != 1 {
		t.Fatalf("cycle list total = %d, want 1", list.Total)
	}

	readOnly := e.token(rbac.ScheduleRead, rbac.CompanyAccessAll)
	decode[contract.ResponseScheduleCycle](t, e.do("GET", path, readOnly, nil), 200)
	if rec := e.do("PATCH", path, readOnly, contract.RequestScheduleCycleUpdate{Active: true}); rec.Code != http.StatusForbidden {
		t.Errorf("read key PATCH = %d, want 403", rec.Code)
	}

	// A Siklus of another location: a team lead of the first location gets 404 and does not see it in the list.
	loc2 := e.secondLocation()
	member2 := e.employee(e.company, loc2, "ACTIVE")
	other, err := e.cycleIn(e.ctx, loc2, "Tim B", 1, []string{member2}, []contract.ScheduleCycleCell{{EmployeeId: member2, DayNo: 1, WorkMode: &wfo}})
	if err != nil {
		t.Fatalf("create the Siklus of L2: %v", err)
	}
	lead := e.tokenFor(e.accountOf(team[0]), rbac.ScheduleRead, rbac.ScheduleRosterManage, rbac.CompanyAccessAll)
	if rec := e.do("GET", apiCycles+"/"+other, lead, nil); rec.Code != http.StatusNotFound {
		t.Errorf("team lead GET of another location = %d, want 404", rec.Code)
	}
	if rec := e.do("PATCH", apiCycles+"/"+other, lead, contract.RequestScheduleCycleUpdate{Active: false}); rec.Code != http.StatusNotFound {
		t.Errorf("team lead PATCH of another location = %d, want 404", rec.Code)
	}
	if list := decode[contract.ResponseScheduleCycleList](t, e.do("GET", apiCycles, lead, nil), 200); list.Total != 1 || list.Items[0].Id != created.Id {
		t.Fatalf("team lead list = %+v, want the Siklus of L1 only", list)
	}
}

// AC125 (HTTP): the lookup answers the day after the latest local date among the active locations of the company: at
// 2027-03-10 12:00 UTC it is 2027-03-10 in Jakarta and 2027-03-11 in Kiritimati (UTC+14), so 2027-03-12.
func TestStartDateTwoZones(t *testing.T) {
	e := newHTTPEnv(t)
	e.otherLocation(e.company, "LK", "Pacific/Kiritimati")
	tok := e.token(rbac.CompanyAccessAll)
	out := decode[contract.ResponseScheduleStartDate](t, e.do("GET", apiStartDate+"?company_id="+e.company, tok, nil), 200)
	if out.EarliestValidFrom == nil || out.EarliestValidFrom.Format(time.DateOnly) != "2027-03-12" {
		t.Fatalf("earliest = %v, want 2027-03-12", out.EarliestValidFrom)
	}
	if out.OwnLocationId != nil {
		t.Fatalf("an account with no employee got the own location %v", *out.OwnLocationId)
	}
	scoped := e.token()
	e.exec(`INSERT INTO account_companies (account_id, company_id) VALUES ('acc', $1)`, e.other)
	if rec := e.do("GET", apiStartDate+"?company_id="+e.company, scoped, nil); rec.Code != http.StatusNotFound {
		t.Errorf("a company outside the access list = %d, want 404", rec.Code)
	}
}

// AC156: the own location is the primary placement. A non-primary placement and an account with no employee answer
// null. No parameter selects another employee.
func TestStartDateOwnLocation(t *testing.T) {
	e := newHTTPEnv(t)
	loc2 := e.secondLocation()
	own := e.employee(e.company, e.location, "ACTIVE")
	other := e.employee(e.company, loc2, "ACTIVE")
	tok := e.tokenFor(e.accountOf(own), rbac.CompanyAccessAll)

	out := decode[contract.ResponseScheduleStartDate](t, e.do("GET", apiStartDate, tok, nil), 200)
	if out.OwnLocationId == nil || *out.OwnLocationId != e.location || out.OwnLocationName == nil || *out.OwnLocationName != "LA" {
		t.Fatalf("own location = %v %v, want LA", out.OwnLocationId, out.OwnLocationName)
	}
	if out.EarliestValidFrom == nil || out.EarliestValidFrom.Format(time.DateOnly) != "2027-03-11" {
		t.Fatalf("earliest = %v, want 2027-03-11 (the company of the placement)", out.EarliestValidFrom)
	}
	// A parameter that names another employee never changes the answer.
	if rec := e.do("GET", apiStartDate+"?employee_id="+other, tok, nil); rec.Code == http.StatusOK {
		got := decode[contract.ResponseScheduleStartDate](t, rec, 200)
		if got.OwnLocationId == nil || *got.OwnLocationId != e.location {
			t.Fatalf("a parameter selected another location: %v", got.OwnLocationId)
		}
	}

	// A temporary placement is not the primary one.
	e.exec(`INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ('assignment_type', 'SCH_TEMP', 'SCH_TEMP', true, now())
		ON CONFLICT (kind, code) DO NOTHING`)
	e.exec(`UPDATE employee_assignments SET assignment_type_id = (SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'SCH_TEMP')
		WHERE employee_id = $1`, own)
	none := decode[contract.ResponseScheduleStartDate](t, e.do("GET", apiStartDate, tok, nil), 200)
	if none.OwnLocationId != nil || none.OwnLocationName != nil || none.EarliestValidFrom != nil {
		t.Fatalf("a non-primary placement answered %+v, want all null", none)
	}
}
