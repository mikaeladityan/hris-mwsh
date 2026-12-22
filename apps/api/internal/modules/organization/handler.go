package organization

import (
	"encoding/json"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler decodes the request, calls the service, and writes the envelope. The service writes the activity log
// entry of a mutation in its transaction (S02). A handler runs after authenticate, requireActive, the permission
// check, and the request validator (internal/modules/doc.go), so its input already has the shape of the contract.
type handler struct{ svc *Service }

// decodeBody reads the JSON body. The validator already checked it, so a failure here is a 400.
func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}
