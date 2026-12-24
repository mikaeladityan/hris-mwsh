package employee

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// issueAccountLink is POST /employees/{id}/account-link (AA-BR3, AA-BR10). The body is optional: it holds only
// `replace_link_id`. The reply holds the plain token once, so it is never cached (AA-BR9). The API has no request body
// logger, and the handler logs no body and no token.
func (h handler) issueAccountLink(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAccountLinkIssue
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	replace := ""
	if in.ReplaceLinkId != nil {
		replace = string(*in.ReplaceLinkId)
	}
	out, err := h.svc.IssueAccountLink(r.Context(), r.PathValue("id"), replace)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

// voidAccountLink is DELETE /employees/{id}/account-link?link_id= (AA-AC39).
func (h handler) voidAccountLink(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.VoidAccountLink(r.Context(), r.PathValue("id"), r.URL.Query().Get("link_id")); err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}
