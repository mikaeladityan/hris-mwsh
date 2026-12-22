package announcement_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// api.md #1: the list answers the page, the total, and the echo of the validated query.
func TestListRouteAnswersTheEnvelopeAndTheQueryEcho(t *testing.T) {
	h := newHEnv(t, nil)
	h.created()
	h.created()

	rec := h.do(http.MethodGet, announcements+"?take=1&page=2&sortBy=title&sortOrder=asc&status=DRAFT", h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	var out contract.ResponseAnnouncementList
	data(t, rec, &out)
	if out.Total != 2 || out.Page != 2 || out.Take != 1 || len(out.Items) != 1 {
		t.Fatalf("list = total %d, page %d, take %d, items %d", out.Total, out.Page, out.Take, len(out.Items))
	}
	for key, want := range map[string]any{"sortBy": "title", "sortOrder": "asc", "status": "DRAFT"} {
		if out.Query[key] != want {
			t.Fatalf("query echo %s = %v, want %v", key, out.Query[key], want)
		}
	}

	rec = h.do(http.MethodGet, announcements, h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &out)
	if out.Page != 1 || out.Take != 25 || out.Query["sortBy"] != "updated_at" || out.Query["sortOrder"] != "desc" {
		t.Fatalf("defaults = page %d, take %d, query %v", out.Page, out.Take, out.Query)
	}
}

// D05, ADR 0026, ADR 0013: a sort column, an order, a status, or a take outside the contract answers 422; so does a
// page window over 10,000.
func TestListRouteRefusesABadQueryWith422(t *testing.T) {
	h := newHEnv(t, nil)
	for _, q := range []string{
		"sortBy=body", "sortBy=title%3BDROP", "sortOrder=sideways", "status=SUPERSEDED", "take=501", "take=0", "page=0",
		"page=21&take=500", "company_id=not-a-guid",
	} {
		t.Run(q, func(t *testing.T) {
			wantStatus(t, h.do(http.MethodGet, announcements+"?"+q, h.managerToken(), nil), http.StatusUnprocessableEntity, "")
		})
	}
}

// BR24, AC12: the list leaves out an announcement whose audience has a company outside the scope.
func TestListRouteLeavesOutAnnouncementsOutsideTheScope(t *testing.T) {
	h := newHEnv(t, nil)
	inA := h.created()
	body := h.createBody()
	body["company_ids"] = []string{h.companyB}
	rec := h.do(http.MethodPost, announcements, h.managerToken(), body)
	wantStatus(t, rec, http.StatusCreated, "")

	h.scopedCtx(h.company)
	scoped := h.token(rbac.AnnouncementRead)
	rec = h.do(http.MethodGet, announcements, scoped, nil)
	wantStatus(t, rec, http.StatusOK, "")
	var out contract.ResponseAnnouncementList
	data(t, rec, &out)
	if out.Total != 1 || out.Items[0].Id != inA.Id {
		t.Fatalf("scoped list = %+v, want only %s", out.Items, inA.Id)
	}
	rec = h.do(http.MethodGet, announcements+"?company_id="+h.companyB, scoped, nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &out)
	if out.Total != 0 || len(out.Items) != 0 {
		t.Fatalf("company filter outside the scope = %+v, want an empty page", out.Items)
	}
}

// AC36: the version read holds the counts and the recipient route pages the pending rows with `overdue`.
func TestVersionCountsAndThePagedRecipientListOverTheRoute(t *testing.T) {
	h := newHEnv(t, nil)
	for i := 0; i < 60; i++ {
		h.employeeIn(h.company)
	}
	body := h.createBody()
	body["due_date"] = "2026-12-20"
	rec := h.do(http.MethodPost, announcements, h.managerToken(), body)
	wantStatus(t, rec, http.StatusCreated, "")
	var created contract.ResponseAnnouncement
	data(t, rec, &created)
	ref := announcement.DraftRef{AnnouncementID: created.Id, VersionID: created.CurrentVersion.Id, Number: 1}
	if _, err := h.svc.Publish(h.ctx, ref.AnnouncementID, 1, "key-route-pub"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, h.pool, `INSERT INTO announcement_acknowledgements (announcement_id, version_id, recipient_id, employee_id, account_id, content_hash)
		SELECT r.announcement_id, v.id, r.id, e.id, e.account_id, v.content_hash
		FROM (SELECT * FROM announcement_recipients WHERE announcement_id = $1 ORDER BY id LIMIT 45) r
		JOIN employees e ON e.id = r.employee_id JOIN announcement_versions v ON v.id = $2`, ref.AnnouncementID, ref.VersionID)

	rec = h.do(http.MethodGet, announcements+"/"+created.Id+"/versions/1", h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	var v contract.ResponseAnnouncementVersion
	data(t, rec, &v)
	if v.RecipientCount != 60 || v.AckCount == nil || *v.AckCount != 45 || v.PendingCount == nil || *v.PendingCount != 15 ||
		v.ContentHash == nil || v.SettingsVersions == nil {
		t.Fatalf("version = %+v", v)
	}

	path := announcements + "/" + created.Id + "/versions/1/recipients?status=pending&take=10"
	rec = h.do(http.MethodGet, path+"&page=2", h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	var list contract.ResponseAnnouncementRecipientList
	data(t, rec, &list)
	if list.Total != 15 || len(list.Items) != 5 || list.Page != 2 || list.Take != 10 || list.Query["status"] != "pending" {
		t.Fatalf("pending page 2 = total %d, items %d, page %d, take %d, query %v", list.Total, len(list.Items), list.Page, list.Take, list.Query)
	}
	for _, it := range list.Items {
		if it.AcknowledgedAt != nil || !it.Overdue || it.EmployeeStatus != contract.EmployeeStatusACTIVE {
			t.Fatalf("row = %+v, want pending, overdue, ACTIVE", it)
		}
	}
	for _, q := range []string{"status=done", "take=501", "page=0"} {
		wantStatus(t, h.do(http.MethodGet, announcements+"/"+created.Id+"/versions/1/recipients?"+q, h.managerToken(), nil),
			http.StatusUnprocessableEntity, "")
	}
	wantStatus(t, h.do(http.MethodGet, announcements+"/"+created.Id+"/versions/9/recipients", h.managerToken(), nil), http.StatusNotFound, "")
}

// api.md #3: the detail holds the open correction and the history newest first; an unknown id answers 404.
func TestGetRouteAnswersTheDetail(t *testing.T) {
	h := newHEnv(t, nil)
	created := h.created()
	h.publishDirect(announcement.DraftRef{AnnouncementID: created.Id, VersionID: created.CurrentVersion.Id, Number: 1})
	wantStatus(t, h.do(http.MethodPost, announcements+"/"+created.Id+"/versions", h.managerToken(), nil), http.StatusCreated, "")

	rec := h.do(http.MethodGet, announcements+"/"+created.Id, h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	var d contract.ResponseAnnouncement
	data(t, rec, &d)
	if d.CurrentVersion.Number != 1 || d.OpenVersion == nil || d.OpenVersion.Number != 2 || len(d.Versions) != 2 || d.Versions[0].Number != 2 {
		t.Fatalf("detail = %+v", d)
	}
	wantStatus(t, h.do(http.MethodGet, announcements+"/"+unknownID, h.managerToken(), nil), http.StatusNotFound, "")
	wantStatus(t, h.do(http.MethodGet, announcements+"/not-a-guid", h.managerToken(), nil), http.StatusUnprocessableEntity, "")
}

// api.md #14: the audience count of an unsaved audience and of a stored announcement; a count over the Settings cap
// answers 422 AUDIENCE_TOO_LARGE; a form audience with no mode answers 422.
func TestAudienceCountRoute(t *testing.T) {
	h := newHEnv(t, map[string]string{"announcement.max_recipients": "2"})
	h.employeeIn(h.company)
	h.employeeIn(h.company)

	q := url.Values{"audience_mode": {"filters"}, "company_ids": {h.company}}
	rec := h.do(http.MethodGet, apiBase+"/audience-count?"+q.Encode(), h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	var out contract.ResponseAnnouncementAudienceCount
	data(t, rec, &out)
	if out.MatchingCount != 2 || out.Fixed {
		t.Fatalf("count = %+v, want 2 and not fixed", out)
	}

	created := h.created()
	rec = h.do(http.MethodGet, apiBase+"/audience-count?announcement_id="+created.Id, h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	data(t, rec, &out)
	if out.MatchingCount != 2 || out.Fixed {
		t.Fatalf("stored audience count = %+v", out)
	}

	h.employeeIn(h.company)
	wantStatus(t, h.do(http.MethodGet, apiBase+"/audience-count?"+q.Encode(), h.managerToken(), nil),
		http.StatusUnprocessableEntity, announcement.CodeAudienceTooLarge)
	wantStatus(t, h.do(http.MethodGet, apiBase+"/audience-count", h.managerToken(), nil), http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodGet, apiBase+"/audience-count?announcement_id="+unknownID, h.managerToken(), nil), http.StatusNotFound, "")
}

// BR27, api.md #15: the lookup returns only employees in scope and is bounded.
func TestEmployeeLookupRoute(t *testing.T) {
	h := newHEnv(t, nil)
	inA := h.employeeIn(h.company)
	h.employeeIn(h.companyB)

	h.scopedCtx(h.company)
	scoped := h.token(rbac.AnnouncementManage)
	rec := h.do(http.MethodGet, apiBase+"/employee-lookup?search=Karyawan", scoped, nil)
	wantStatus(t, rec, http.StatusOK, "")
	var out contract.ResponseAnnouncementEmployeeLookup
	data(t, rec, &out)
	if len(out.Items) != 1 || out.Items[0].Id != inA || out.Items[0].Company.Id != h.company {
		t.Fatalf("lookup = %+v, want only the employee of company A", out.Items)
	}
	wantStatus(t, h.do(http.MethodGet, apiBase+"/employee-lookup?take=21", scoped, nil), http.StatusUnprocessableEntity, "")
	wantStatus(t, h.do(http.MethodGet, apiBase+"/employee-lookup?search="+strings.Repeat("a", 101), scoped, nil), http.StatusUnprocessableEntity, "")
}

// AC55, api.md #16: the form config answers the Settings values; a missing key answers 422 that names it.
func TestFormConfigRoute(t *testing.T) {
	h := newHEnv(t, map[string]string{"announcement.ack_required_default": "true", "announcement.default_display_days": "21"})
	rec := h.do(http.MethodGet, apiBase+"/form-config", h.managerToken(), nil)
	wantStatus(t, rec, http.StatusOK, "")
	var out contract.ResponseAnnouncementFormConfig
	data(t, rec, &out)
	if !out.AckRequiredDefault || out.DefaultDisplayDays != 21 {
		t.Fatalf("config = %+v", out)
	}

	missing := newHEnv(t, map[string]string{"announcement.default_display_days": ""})
	rec = missing.do(http.MethodGet, apiBase+"/form-config", missing.managerToken(), nil)
	wantStatus(t, rec, http.StatusUnprocessableEntity, "SETTING_NOT_SET")
	if !strings.Contains(rec.Body.String(), "announcement.default_display_days") {
		t.Fatalf("body = %s, want the key name", rec.Body.String())
	}
}
