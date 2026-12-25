package employee

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler decodes the request, calls the service, and writes the envelope. The service writes the activity
// log entry of the create in its transaction (S02). A handler runs after authenticate, requireActive, the
// permission check, and the request validator, so its input already has the shape of the contract.
type handler struct{ svc *Service }

// create is POST /employees. A replay of the same idempotency key and payload also answers 201 (BR14).
func (h handler) create(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestEmployeeCreate
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	out, err := h.svc.Create(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

// listTake is the default page size of the list (api.md → List query).
const listTake = 25

// list is GET /employees. The validator checked the types, the enums, and the bounds of the query.
func (h handler) list(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	q := filterQuery(values)
	q.Page, q.Take = 1, listTake
	if n, err := strconv.ParseInt(values.Get("page"), 10, 32); err == nil {
		q.Page = int32(n)
	}
	if n, err := strconv.ParseInt(values.Get("take"), 10, 32); err == nil {
		q.Take = int32(n)
	}
	if err := httpx.CheckListWindow(int(q.Page), int(q.Take)); err != nil {
		return err
	}
	q.Echo = contract.QueryEcho{"page": q.Page, "take": q.Take, "sortBy": q.SortBy, "sortOrder": q.SortOrder}
	for key, value := range map[string]string{
		"search": q.Search, "company_id": q.CompanyID, "status": q.Status, "division_id": q.DivisionID,
		"location_id": q.LocationID, "account_state": q.AccountState,
	} {
		if value != "" {
			q.Echo[key] = value
		}
	}
	out, err := h.svc.List(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// filterQuery reads the filters and the sort that the list and the selection share. The validator checked the enums.
func filterQuery(values url.Values) listQuery {
	q := listQuery{
		SortBy: "employee_number", SortOrder: "asc",
		Search: strings.TrimSpace(values.Get("search")), CompanyID: values.Get("company_id"), Status: values.Get("status"),
		DivisionID: values.Get("division_id"), LocationID: values.Get("location_id"), AccountState: values.Get("account_state"),
	}
	if v := values.Get("sortBy"); v != "" {
		q.SortBy = v
	}
	if v := values.Get("sortOrder"); v != "" {
		q.SortOrder = v
	}
	return q
}

// selection is GET /employees/selection (AA-AC19).
func (h handler) selection(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.Selection(r.Context(), filterQuery(r.URL.Query()))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// get is GET /employees/{id}.
func (h handler) get(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// update is PATCH /employees/{id}. The body is read twice: into the contract type for the values, and into a
// key map to tell a missing key (keep) from a null one (clear).
func (h handler) update(w http.ResponseWriter, r *http.Request) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	var in contract.RequestEmployeeUpdate
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &in) != nil || json.Unmarshal(raw, &keys) != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	present := make(map[string]bool, len(keys))
	for key := range keys {
		present[key] = true
	}
	out, err := h.svc.Edit(r.Context(), r.PathValue("id"), in, present)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// getSensitive is GET /employees/{id}/sensitive (the reveal, BR44).
func (h handler) getSensitive(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.RevealSensitive(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// setAccountEmail is POST /employees/{id}/account/email (BR56).
func (h handler) setAccountEmail(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestEmployeeAccountEmail
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	out, err := h.svc.SetAccountEmail(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// reactivateAccount is POST /employees/{id}/account/reactivate (BR39). It takes no body.
func (h handler) reactivateAccount(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.ReactivateAccount(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}

// changeStatus is POST /employees/{id}/status.
func (h handler) changeStatus(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestEmployeeStatusChange
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	out, err := h.svc.ChangeStatus(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// statusHistory is GET /employees/{id}/status-history.
func (h handler) statusHistory(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.StatusHistory(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// getFormConfig is GET /form-config.
func (h handler) getFormConfig(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.FormConfig(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
