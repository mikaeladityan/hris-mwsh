package attendance

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The HR read routes: the permission check ran, the validator checked the query. The scope is the caller's, read in the
// service (S05).

func (h handler) listRecords(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	q := r.URL.Query()
	page, take := intQuery(r, "page"), intQuery(r, "take")
	out, err := h.svc.listRecords(r.Context(), user, recordFilter{
		month: q.Get("month"), employeeID: q.Get("employee_id"), workMode: q.Get("work_mode"), locationID: q.Get("location_id"),
		divisionID: q.Get("division_id"), sortBy: q.Get("sortBy"), sortOrder: q.Get("sortOrder"), page: page, take: take,
	})
	if err != nil {
		return err
	}
	out.Query = echoQuery(r, page, take, "month", "employee_id", "division_id", "work_mode", "location_id", "sortBy", "sortOrder")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getRecord(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.getRecord(r.Context(), user, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) getRecordEvidence(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.recordEvidence(r.Context(), user, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func dateQuery(r *http.Request, key string) *time.Time {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil
	}
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil // the validator refused a bad date before this point
	}
	return &t
}

func (h handler) listAnomalies(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	q := r.URL.Query()
	page, take := intQuery(r, "page"), intQuery(r, "take")
	out, err := h.svc.listAnomalies(r.Context(), user, anomalyFilter{
		kind: q.Get("kind"), divisionID: q.Get("division_id"), from: dateQuery(r, "from"), until: dateQuery(r, "until"), page: page, take: take,
	})
	if err != nil {
		return err
	}
	out.Query = echoQuery(r, page, take, "kind", "division_id", "from", "until")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) lookupEmployees(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	out, err := h.svc.lookupEmployees(r.Context(), user, r.URL.Query().Get("search"), intQuery(r, "take"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
