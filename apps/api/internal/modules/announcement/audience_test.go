package announcement_test

import (
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
)

func filtersOf(companies ...string) announcement.Audience {
	return announcement.Audience{Mode: store.AnnouncementAudienceModeFilters, CompanyIDs: companies}
}

// The audience count of an unsaved audience: the ACTIVE employees of the companies, with no SUSPENDED employee.
func TestAudienceCountOfAnUnsavedAudienceCountsActiveEmployees(t *testing.T) {
	s := newSEnv(t, nil)
	s.employeeIn(s.company)
	s.employeeIn(s.company)
	suspended := s.employeeIn(s.company)
	mustExec(t, s.pool, `UPDATE employees SET status = 'SUSPENDED' WHERE id = $1`, suspended)
	s.employeeIn(s.companyB)

	count, fixed, err := s.svc.AudienceCount(s.ctx, announcement.AudienceCountInput{Audience: filtersOf(s.company)})

	if err != nil || count != 2 || fixed {
		t.Fatalf("AudienceCount = %d, fixed %v, err %v; want 2, false, nil", count, fixed, err)
	}
	count, _, err = s.svc.AudienceCount(s.ctx, announcement.AudienceCountInput{
		Audience: announcement.Audience{Mode: store.AnnouncementAudienceModeFilters, AllCompanies: true},
	})
	if err != nil || count != 3 {
		t.Fatalf("every company = %d, err %v; want 3", count, err)
	}
}

// BR7: the count never reads a company outside the scope.
func TestAudienceCountRefusesACompanyOutsideTheScope(t *testing.T) {
	s := newSEnv(t, nil)
	scoped := s.scopedCtx(s.company)

	_, _, err := s.svc.AudienceCount(scoped, announcement.AudienceCountInput{Audience: filtersOf(s.companyB)})
	wantApp(t, err, 404, "")
	_, _, err = s.svc.AudienceCount(scoped, announcement.AudienceCountInput{
		Audience: announcement.Audience{Mode: store.AnnouncementAudienceModeFilters, AllCompanies: true},
	})
	wantApp(t, err, 404, "")

	ofB := s.mustCreate(func() announcement.CreateInput { in := s.input(); in.Audience = filtersOf(s.companyB); return in }())
	_, _, err = s.svc.AudienceCount(scoped, announcement.AudienceCountInput{AnnouncementID: ofB.AnnouncementID})
	wantApp(t, err, 404, "")
}

// AC55, S22: a count over `announcement.max_recipients` answers 422 AUDIENCE_TOO_LARGE.
func TestAudienceCountOverTheCapAnswers422(t *testing.T) {
	s := newSEnv(t, map[string]string{"announcement.max_recipients": "2"})
	for i := 0; i < 3; i++ {
		s.employeeIn(s.company)
	}

	_, _, err := s.svc.AudienceCount(s.ctx, announcement.AudienceCountInput{Audience: filtersOf(s.company)})

	wantApp(t, err, 422, announcement.CodeAudienceTooLarge)

	exact := newSEnv(t, map[string]string{"announcement.max_recipients": "3"})
	for i := 0; i < 3; i++ {
		exact.employeeIn(exact.company)
	}
	count, _, err := exact.svc.AudienceCount(exact.ctx, announcement.AudienceCountInput{Audience: filtersOf(exact.company)})
	if err != nil || count != 3 {
		t.Fatalf("a count equal to the cap = %d, err %v; want 3, nil", count, err)
	}
}

// With an announcement the count is the stored audience before the first publish (fixed false) and the stored
// recipient count after it (fixed true).
func TestAudienceCountOfAnAnnouncement(t *testing.T) {
	s := newSEnv(t, nil)
	e1, e2 := s.employeeIn(s.company), s.employeeIn(s.company)
	s.employeeIn(s.company)
	ref := s.mustCreate(s.input())

	count, fixed, err := s.svc.AudienceCount(s.ctx, announcement.AudienceCountInput{AnnouncementID: ref.AnnouncementID})
	if err != nil || count != 3 || fixed {
		t.Fatalf("before the publish = %d, fixed %v, err %v; want 3, false, nil", count, fixed, err)
	}

	mustExec(t, s.pool, `UPDATE announcements SET recipients_fixed_at = now(), recipients_fixed_date = '2026-12-23' WHERE id = $1`, ref.AnnouncementID)
	mustExec(t, s.pool, `INSERT INTO announcement_recipients (announcement_id, employee_id) VALUES ($1, $2), ($1, $3)`, ref.AnnouncementID, e1, e2)
	count, fixed, err = s.svc.AudienceCount(s.ctx, announcement.AudienceCountInput{AnnouncementID: ref.AnnouncementID})
	if err != nil || count != 2 || !fixed {
		t.Fatalf("after the publish = %d, fixed %v, err %v; want 2, true, nil", count, fixed, err)
	}
}

// An edit that changes the mode starts from an empty audience of the new mode, and the stored companies follow the
// listed employees.
func TestUpdateSwitchesTheAudienceMode(t *testing.T) {
	s := newSEnv(t, nil)
	emp := s.employeeIn(s.companyB)
	ref := s.mustCreate(s.input())

	mode := store.AnnouncementAudienceModeEmployees
	ids := []string{emp}
	if _, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{
		Audience: announcement.AudiencePatch{Mode: &mode, EmployeeIDs: &ids},
	}); err != nil {
		t.Fatalf("switch to employees: %v", err)
	}
	if got := queryString(t, s.pool, `SELECT audience_mode::text FROM announcements WHERE id = $1`, ref.AnnouncementID); got != "employees" {
		t.Fatalf("mode = %s, want employees", got)
	}
	if got := queryString(t, s.pool, `SELECT company_id FROM announcement_audience_companies WHERE announcement_id = $1`, ref.AnnouncementID); got != s.companyB {
		t.Fatalf("derived company = %s, want company B", got)
	}

	back := store.AnnouncementAudienceModeFilters
	companies := []string{s.company}
	if _, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{
		Audience: announcement.AudiencePatch{Mode: &back, CompanyIDs: &companies},
	}); err != nil {
		t.Fatalf("switch back to filters: %v", err)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_audience_employees WHERE announcement_id = $1`, ref.AnnouncementID); got != 0 {
		t.Fatalf("listed employees = %d after the switch back, want 0", got)
	}
	if got := queryString(t, s.pool, `SELECT company_id FROM announcement_audience_companies WHERE announcement_id = $1`, ref.AnnouncementID); got != s.company {
		t.Fatalf("company = %s, want company A", got)
	}
}

// BR7: "every company" and a company list are not set together; an edit that sets one clears the other.
func TestUpdateAllCompaniesNeedsTheScope(t *testing.T) {
	s := newSEnv(t, nil)
	ref := s.mustCreate(s.input())
	all := true

	if _, err := s.svc.Update(s.scopedCtx(s.company), ref.AnnouncementID, 1, announcement.UpdateInput{
		Audience: announcement.AudiencePatch{AllCompanies: &all},
	}); err == nil {
		t.Fatal("a scoped user set every company")
	} else {
		wantApp(t, err, 404, "")
	}
	if _, err := s.svc.Update(s.ctx, ref.AnnouncementID, 1, announcement.UpdateInput{
		Audience: announcement.AudiencePatch{AllCompanies: &all},
	}); err != nil {
		t.Fatalf("every company with the access to all: %v", err)
	}
	if got := queryInt(t, s.pool, `SELECT count(*)::int FROM announcement_audience_companies WHERE announcement_id = $1`, ref.AnnouncementID); got != 0 {
		t.Fatalf("company rows = %d, want 0 for every company", got)
	}
}

// The lookup returns only employees of the scope, matches the name or the number, and treats the wildcards as text.
func TestEmployeeLookupReturnsOnlyEmployeesInScope(t *testing.T) {
	s := newSEnv(t, nil)
	inA := s.employeeIn(s.company)
	inB := s.employeeIn(s.companyB)
	scoped := s.scopedCtx(s.company)

	items, err := s.svc.EmployeeLookup(scoped, "Karyawan", 0)
	if err != nil || len(items) != 1 || items[0].Id != inA || items[0].Company.Id != s.company || items[0].Company.Code != "ANC" {
		t.Fatalf("scoped lookup = %+v, err %v; want only the employee of company A", items, err)
	}
	all, err := s.svc.EmployeeLookup(s.ctx, "karyawan uji", 10)
	if err != nil || len(all) != 2 {
		t.Fatalf("lookup with the access to all = %d items, err %v; want 2", len(all), err)
	}
	for _, item := range all {
		if item.Id != inA && item.Id != inB {
			t.Fatalf("unexpected employee %s", item.Id)
		}
	}
	if none, err := s.svc.EmployeeLookup(s.ctx, "%", 10); err != nil || len(none) != 0 {
		t.Fatalf("a wildcard search = %d items, err %v; want 0 (literal text)", len(none), err)
	}
	if byNumber, err := s.svc.EmployeeLookup(s.ctx, strings.ToLower(items[0].EmployeeNumber[:6]), 10); err != nil || len(byNumber) == 0 {
		t.Fatalf("a search by number part = %d items, err %v; want a match", len(byNumber), err)
	}
}

// The lookup shows a short list: a take over 20 answers 422, and a user with an empty access list sees nothing.
func TestEmployeeLookupBoundsAndAnEmptyScope(t *testing.T) {
	s := newSEnv(t, nil)
	s.employeeIn(s.company)

	_, err := s.svc.EmployeeLookup(s.ctx, "", 21)
	wantFieldIssue(t, err, "take")
	_, err = s.svc.EmployeeLookup(s.ctx, "", -1)
	wantFieldIssue(t, err, "take")

	none, err := s.svc.EmployeeLookup(s.scopedCtx(), "", 10)
	if err != nil || len(none) != 0 {
		t.Fatalf("an empty access list = %d items, err %v; want 0", len(none), err)
	}
}
