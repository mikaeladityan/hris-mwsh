package employee

import (
	"encoding/json"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The decision handlers (plan T16): submit, approve, reject, and cancel. The service owns the check order (permission,
// scope, not the uploader, state) and the activity line; a handler only decodes the body and writes the status.

// decodeImportBody reads the JSON body of a decision. The validator already checked the shape against the spec.
func decodeImportBody[T any](r *http.Request) (T, error) {
	var in T
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return in, httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return in, nil
}

// importSubmit is POST /import/batches/{id}/submit.
func (h handler) importSubmit(w http.ResponseWriter, r *http.Request) error {
	in, err := decodeImportBody[contract.RequestEmployeeImportSubmit](r)
	if err != nil {
		return err
	}
	out, err := h.svc.SubmitImportBatch(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// importApprove is POST /import/batches/{id}/approve. It answers 202 with the batch in APPROVED: the job is queued and
// the worker moves the batch to PUBLISHING (L358).
func (h handler) importApprove(w http.ResponseWriter, r *http.Request) error {
	in, err := decodeImportBody[contract.RequestEmployeeImportApprove](r)
	if err != nil {
		return err
	}
	out, err := h.svc.ApproveImportBatch(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, out)
	return nil
}

// importReject is POST /import/batches/{id}/reject.
func (h handler) importReject(w http.ResponseWriter, r *http.Request) error {
	in, err := decodeImportBody[contract.RequestEmployeeImportReject](r)
	if err != nil {
		return err
	}
	out, err := h.svc.RejectImportBatch(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// importCancel is POST /import/batches/{id}/cancel. The call has no body.
func (h handler) importCancel(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.CancelImportBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
