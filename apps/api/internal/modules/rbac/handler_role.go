package rbac

import (
	"net/http"
	"strconv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func (h handler) listRoles(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	pageNo, take, err := pageParams(values)
	if err != nil {
		return err
	}
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	result, err := h.svc.ListRoles(r.Context(), user, roleQuery{
		Page: pageNo, Take: take,
		DivisionID: optional(values, "division_id"), PositionID: optional(values, "position_id"), Search: optional(values, "search"),
		Echo: echo(values, pageNo, take, "division_id", "position_id", "search"),
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, result)
	return nil
}

func (h handler) getRole(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	role, err := h.svc.GetRole(r.Context(), user, r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, role)
	return nil
}

func (h handler) createRole(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		DivisionID string `json:"division_id"`
		PositionID string `json:"position_id"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	role, err := h.svc.CreateRole(r.Context(), body.DivisionID, body.PositionID)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Create, `Jabatan "`+role.Name+`" dibuat (`+role.Slug+`)`)
	httpx.WriteSuccess(w, http.StatusCreated, role)
	return nil
}

func (h handler) updateRolePermissions(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Permissions []string `json:"permissions"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	// More keys than the registry holds cannot all be valid. Refuse before uniqueKeys loops (S2-F5).
	if len(body.Permissions) > len(rbac.Keys) {
		return invalid("too_big", "Daftar hak akses melebihi jumlah permission key", "permissions")
	}
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	role, err := h.svc.UpdateRolePermissions(r.Context(), r.PathValue("id"), body.Permissions, user.ID)
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Update,
		`Hak akses jabatan "`+role.Name+`" diperbarui (`+strconv.Itoa(len(role.Permissions))+` key)`)
	httpx.WriteSuccess(w, http.StatusOK, role)
	return nil
}

func (h handler) deleteRole(w http.ResponseWriter, r *http.Request) error {
	deleted, err := h.svc.DeleteRole(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Delete, `Jabatan "`+deleted.Name+`" dihapus`)
	httpx.WriteSuccess(w, http.StatusOK, messageDTO{Message: "Jabatan berhasil dihapus"})
	return nil
}

func (h handler) listPermissions(w http.ResponseWriter, _ *http.Request) error {
	httpx.WriteSuccess(w, http.StatusOK, h.svc.ListPermissions())
	return nil
}
