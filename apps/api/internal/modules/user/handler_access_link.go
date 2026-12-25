package user

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

// issueAccessLink is POST /users/{id}/access-link (UA-BR2). The body is optional and holds only `replace_link_id`. A
// body with any other field is a 422: the spec schema is open, so the handler refuses the field, and a `password` never
// reaches the service (UA-AC5). The reply holds the plain token once, so it is never cached (AA-AB8). The API has no
// request body logger, and the handler logs no body and no token.
func (h *handler) issueAccessLink(w http.ResponseWriter, r *http.Request) error {
	actor, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var in contract.RequestAccountLinkIssue
	if err := dec.Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		if strings.HasPrefix(err.Error(), "json: unknown field") {
			return errValidation("unrecognized_keys", "Body hanya boleh berisi replace_link_id")
		}
		return httpx.BadRequest("Request body could not be read", "")
	}
	replace := ""
	if in.ReplaceLinkId != nil {
		replace = string(*in.ReplaceLinkId)
	}
	out, err := h.links.issue(r.Context(), actor, r.PathValue("id"), replace)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

// voidAccessLink is DELETE /users/{id}/access-link?link_id= (AA-AC39).
func (h *handler) voidAccessLink(w http.ResponseWriter, r *http.Request) error {
	actor, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	if err := h.links.void(r.Context(), actor, r.PathValue("id"), r.URL.Query().Get("link_id")); err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.OkResult{Ok: true})
	return nil
}
