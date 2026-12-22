package announcement

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// list is GET /announcements (#1).
func (h handler) list(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	in := ListQuery{
		Status: q.Get("status"), CompanyID: q.Get("company_id"), Page: intQuery(r, "page"), Take: intQuery(r, "take"),
		SortBy: q.Get("sortBy"), SortOrder: q.Get("sortOrder"),
	}
	page, take := orDefault(in.Page, 1), orDefault(in.Take, defaultTake)
	if err := httpx.CheckListWindow(page, take); err != nil {
		return err
	}
	res, err := h.svc.List(r.Context(), in)
	if err != nil {
		return err
	}
	echo := echoQuery(r, page, take, "status", "company_id")
	echo["sortBy"], echo["sortOrder"] = orString(in.SortBy, "updated_at"), orString(in.SortOrder, "desc")

	out := contract.ResponseAnnouncementList{
		Items: make([]contract.ResponseAnnouncementListItem, len(res.Items)),
		Page:  page, Take: take, Total: res.Total, Query: echo,
	}
	for i, it := range res.Items {
		out.Items[i] = contract.ResponseAnnouncementListItem{
			Id: it.ID, Title: it.Title, VersionNumber: it.VersionNumber, Status: contract.AnnouncementVersionStatus(it.Status),
			RecipientCount: it.RecipientCount, AckCount: it.AckCount, PublishedAt: timePtrOut(it.PublishedAt),
			CreatedByName: it.CreatedByName, UpdatedAt: timeOut(it.UpdatedAt),
			Audience: contract.ResponseAnnouncementAudienceSummary{
				AudienceMode: contract.AnnouncementAudienceMode(it.Audience.Mode), AllCompanies: it.Audience.AllCompanies,
				Companies: companyRefsOut(it.Audience.Companies), EmployeeTypeCount: it.Audience.EmployeeTypeCount,
				DivisionCount: it.Audience.DivisionCount, PositionCount: it.Audience.PositionCount,
				LocationCount: it.Audience.LocationCount, EmployeeCount: it.Audience.EmployeeCount,
			},
		}
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func orString(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// get is GET /announcements/{id} (#3).
func (h handler) get(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, detailOut(out))
	return nil
}

// getVersion is GET /announcements/{id}/versions/{number} (#4).
func (h handler) getVersion(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.GetVersion(r.Context(), r.PathValue("id"), versionNumber(r))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, versionOut(out))
	return nil
}

// recipients is GET /announcements/{id}/versions/{number}/recipients (#13).
func (h handler) recipients(w http.ResponseWriter, r *http.Request) error {
	in := RecipientQuery{Status: r.URL.Query().Get("status"), Page: intQuery(r, "page"), Take: intQuery(r, "take")}
	page, take := orDefault(in.Page, 1), orDefault(in.Take, defaultTake)
	if err := httpx.CheckListWindow(page, take); err != nil {
		return err
	}
	res, err := h.svc.Recipients(r.Context(), r.PathValue("id"), versionNumber(r), in)
	if err != nil {
		return err
	}
	out := contract.ResponseAnnouncementRecipientList{
		Items: make([]contract.ResponseAnnouncementRecipient, len(res.Items)),
		Page:  page, Take: take, Total: res.Total, Query: echoQuery(r, page, take, "status"),
	}
	for i, it := range res.Items {
		out.Items[i] = contract.ResponseAnnouncementRecipient{
			EmployeeId: it.EmployeeID, EmployeeNumber: it.EmployeeNumber, FullName: it.FullName,
			EmployeeStatus: contract.EmployeeStatus(it.EmployeeStatus), AcknowledgedAt: timePtrOut(it.AcknowledgedAt),
			Overdue: it.Overdue,
		}
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// audienceCount is GET /audience-count (#14). With announcement_id it reads the stored audience; without it the
// query holds the audience of a form that is not saved yet.
func (h handler) audienceCount(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	in := AudienceCountInput{AnnouncementID: q.Get("announcement_id")}
	if in.AnnouncementID == "" {
		mode := q.Get("audience_mode")
		if mode == "" {
			return issue("required", "audience_mode wajib diisi tanpa announcement_id", "audience_mode")
		}
		in.Audience = Audience{
			Mode: store.AnnouncementAudienceMode(mode), AllCompanies: q.Get("all_companies") == "true",
			CompanyIDs: splitList(r, "company_ids"), EmployeeTypeIDs: splitList(r, "employee_type_ids"),
			DivisionIDs: splitList(r, "division_ids"), PositionIDs: splitList(r, "position_ids"),
			LocationIDs: splitList(r, "location_ids"), EmployeeIDs: splitList(r, "employee_ids"),
		}
	}
	count, fixed, err := h.svc.AudienceCount(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseAnnouncementAudienceCount{MatchingCount: count, Fixed: fixed})
	return nil
}

// employeeLookup is GET /employee-lookup (#15).
func (h handler) employeeLookup(w http.ResponseWriter, r *http.Request) error {
	items, err := h.svc.EmployeeLookup(r.Context(), r.URL.Query().Get("search"), intQuery(r, "take"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseAnnouncementEmployeeLookup{Items: items})
	return nil
}

// formConfig is GET /form-config (#16).
func (h handler) formConfig(w http.ResponseWriter, r *http.Request) error {
	cfg, err := h.svc.FormConfig(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseAnnouncementFormConfig{
		AckRequiredDefault: cfg.AckRequiredDefault, DefaultDisplayDays: cfg.DefaultDisplayDays,
	})
	return nil
}
