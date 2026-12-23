package schedule

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// stateOfRoster is the short answer of a transition: the wire spec of submit, return, approve, and lock names the
// state, not the whole roster.
func stateOfRoster(r contract.ResponseScheduleRoster) contract.ResponseScheduleRosterState {
	return contract.ResponseScheduleRosterState{
		Id: r.Id, IsCurrent: r.IsCurrent, RevisionNo: r.RevisionNo, RowVersion: r.RowVersion, Status: r.Status,
	}
}

func (h handler) submitRoster(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleRosterSubmit
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.SubmitRoster(r.Context(), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, stateOfRoster(out))
	return nil
}

func (h handler) returnRoster(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleRosterReturn
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.ReturnRoster(r.Context(), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, stateOfRoster(out))
	return nil
}

func (h handler) approveRoster(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.ApproveRoster(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, stateOfRoster(out))
	return nil
}

func (h handler) lockRoster(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.LockRoster(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, stateOfRoster(out))
	return nil
}

func (h handler) startRevision(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleRosterRevision
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.StartRevision(r.Context(), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) correctEntry(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestScheduleRosterCorrection
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CorrectEntry(r.Context(), r.PathValue("id"), body)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}
