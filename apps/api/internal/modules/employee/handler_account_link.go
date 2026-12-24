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

// bulkAccountLinks is POST /account-links/bulk (AA-BR14). The reply holds the plain tokens once, so it is never cached
// (AA-AB8). It answers 200 with one item per id, also for a mix of in-scope, out-of-scope, and unknown ids (S09).
func (h handler) bulkAccountLinks(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAccountLinkEmployeeIds
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	out, err := h.svc.BulkAccountLinks(r.Context(), in.EmployeeIds)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// previewAccountLinks is POST /account-links/preview. It writes nothing and holds no personal data (S09).
func (h handler) previewAccountLinks(w http.ResponseWriter, r *http.Request) error {
	var in contract.RequestAccountLinkEmployeeIds
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	out, err := h.svc.PreviewAccountLinks(r.Context(), in.EmployeeIds)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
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
