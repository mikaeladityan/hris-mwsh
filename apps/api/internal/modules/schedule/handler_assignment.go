package schedule

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listAssignments(w http.ResponseWriter, r *http.Request) error {
	page, take, err := pageOf(r, defaultTake)
	if err != nil {
		return err
	}
	values := r.URL.Query()
	q := AssignmentListQuery{
		Page: page, Take: take, Search: strings.TrimSpace(values.Get("search")), PatternID: values.Get("pattern_id"),
		TargetLevel: values.Get("target_level"), Status: values.Get("status"),
	}
	q.Echo = contract.QueryEcho{"page": page, "take": take}
	for key, value := range map[string]string{
		"search": q.Search, "pattern_id": q.PatternID, "target_level": q.TargetLevel, "status": q.Status,
	} {
		if value != "" {
			q.Echo[key] = value
		}
	}
	out, err := h.svc.ListAssignments(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createAssignment(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleAssignmentCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id, err := h.svc.CreateAssignment(r.Context(), body)
	if err != nil {
		return err
	}
	return h.writeAssignment(w, r, http.StatusCreated, id)
}

func (h handler) endAssignment(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleAssignmentEnd
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := h.svc.EndAssignment(r.Context(), id, body); err != nil {
		return err
	}
	return h.writeAssignment(w, r, http.StatusOK, id)
}

func (h handler) cancelAssignment(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleAssignmentCancel
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	id := r.PathValue("id")
	if err := h.svc.CancelAssignment(r.Context(), id, body.Reason); err != nil {
		return err
	}
	return h.writeAssignment(w, r, http.StatusOK, id)
}

func (h handler) writeAssignment(w http.ResponseWriter, r *http.Request, status int, id string) error {
	out, err := h.svc.GetAssignment(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, status, out)
	return nil
}
