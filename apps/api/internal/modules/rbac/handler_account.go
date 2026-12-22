package rbac

import (
	"fmt"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
)

func (h handler) listAccounts(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	pageNo, take, err := pageParams(values)
	if err != nil {
		return err
	}
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	result, err := h.svc.ListAccounts(r.Context(), user, accountQuery{
		Page: pageNo, Take: take, Search: optional(values, "search"), RoleID: optional(values, "role_id"),
		Echo: echo(values, pageNo, take, "search", "role_id"),
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, result)
	return nil
}

func (h handler) assignAccountRole(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		RoleID string `json:"role_id"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	// In an act-as session the user is the target. The real actor must not change its own Role either (S2-F1).
	if user.Act != nil && user.Act.ID == r.PathValue("id") {
		return forbidden("Tidak dapat mengubah jabatan akun sendiri")
	}
	account, err := h.svc.AssignRole(r.Context(), user, r.PathValue("id"), body.RoleID)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Update,
		"Akun "+account.Email+` ditetapkan ke jabatan "`+account.Role.Name+`"`)
	httpx.WriteSuccess(w, http.StatusOK, account)
	return nil
}

func (h handler) getAccountCompanies(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, err := h.svc.GetAccountCompanies(r.Context(), user, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) replaceAccountCompanies(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		CompanyIDs     []string `json:"company_ids"`
		IdempotencyKey string   `json:"idempotency_key"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, replayed, err := h.svc.ReplaceAccountCompanies(r.Context(), user, r.PathValue("id"), body.CompanyIDs, body.IdempotencyKey)
	if err != nil {
		return err
	}
	if !replayed {
		h.svc.logActivity(r.Context(), activity.Update,
			fmt.Sprintf("Akses perusahaan akun %s diubah menjadi %d perusahaan", r.PathValue("id"), len(out.CompanyIDs)))
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
