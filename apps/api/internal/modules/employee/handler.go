package employee

import (
	"encoding/json"
	"net/http"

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

// getFormConfig is GET /form-config.
func (h handler) getFormConfig(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.FormConfig(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
