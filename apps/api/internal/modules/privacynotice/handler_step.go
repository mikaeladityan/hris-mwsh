package privacynotice

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// approveStep approves the current step (api.md endpoint 7). The route needs one of the three review keys; the
// service checks the key of the current step (S01). The body is empty.
func (h handler) approveStep(w http.ResponseWriter, r *http.Request) error {
	decided, err := h.svc.ApproveStep(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return h.writeDetail(w, r, http.StatusOK, decided.ID)
}

// rejectStep rejects the current step and returns the version to DRAFT (api.md endpoint 8).
func (h handler) rejectStep(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestPrivacyNoticeReject
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	decided, err := h.svc.RejectStep(r.Context(), r.PathValue("id"), body.Reason)
	if err != nil {
		return err
	}
	return h.writeDetail(w, r, http.StatusOK, decided.ID)
}
