package schedule

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listCycles(w http.ResponseWriter, r *http.Request) error {
	page, take, err := pageOf(r, defaultTake)
	if err != nil {
		return err
	}
	values := r.URL.Query()
	q := CycleListQuery{Page: page, Take: take, LocationID: values.Get("location_id"), Search: strings.TrimSpace(values.Get("search"))}
	q.Echo = contract.QueryEcho{"page": page, "take": take}
	if v := values.Get("active"); v != "" {
		active := v == "true"
		q.Active = &active
		q.Echo["active"] = active
	}
	for key, value := range map[string]string{"location_id": q.LocationID, "search": q.Search} {
		if value != "" {
			q.Echo[key] = value
		}
	}
	out, err := h.svc.ListCycles(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createCycle(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleCycleCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id, err := h.svc.CreateCycle(r.Context(), body)
	if err != nil {
		return err
	}
	return h.writeCycle(w, r, http.StatusCreated, id)
}

func (h handler) getCycle(w http.ResponseWriter, r *http.Request) error {
	return h.writeCycle(w, r, http.StatusOK, r.PathValue("id"))
}

func (h handler) replaceCycle(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleCycleReplace
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := h.svc.ReplaceCycle(r.Context(), id, body); err != nil {
		return err
	}
	return h.writeCycle(w, r, http.StatusOK, id)
}

func (h handler) updateCycle(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleCycleUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := h.svc.SetCycleActive(r.Context(), id, body.Active); err != nil {
		return err
	}
	return h.writeCycle(w, r, http.StatusOK, id)
}

func (h handler) writeCycle(w http.ResponseWriter, r *http.Request, status int, id string) error {
	out, err := h.svc.GetCycle(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}
