package rbac

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

func (h handler) listDivisions(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	pageNo, take, err := pageParams(values)
	if err != nil {
		return err
	}
	visibility := visibilityActive
	if v := values.Get("visibility"); v != "" {
		visibility = v
	}
	// Any RBAC read key lists active Divisions; hidden ones are a manage-only view (#114, S05).
	if visibility != visibilityActive {
		user, err := middleware.UserFromRequest(r)
		if err != nil {
			return err
		}
		if !rbac.HasPerm(user, rbac.SystemDivisionManage) {
			return httpx.Forbidden("Hanya pengelola Divisi yang dapat melihat Divisi tersembunyi", "DIVISION_HIDDEN_FORBIDDEN")
		}
	}
	query := echo(values, pageNo, take, "search", "parent_id")
	query["visibility"] = visibility
	result, err := h.svc.ListDivisions(r.Context(), divisionQuery{
		Page: pageNo, Take: take, Search: optional(values, "search"), ParentID: optional(values, "parent_id"),
		Visibility: visibility, Echo: query,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, result)
	return nil
}

func (h handler) divisionTree(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	tree, err := h.svc.DivisionTree(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, tree)
	return nil
}

func (h handler) getDivision(w http.ResponseWriter, r *http.Request) error {
	division, err := h.svc.GetDivision(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, division)
	return nil
}

func (h handler) createDivision(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	name, err := cleanName(body.Name)
	if err != nil {
		return err
	}
	division, err := h.svc.CreateDivision(r.Context(), name, body.ParentID)
	if err != nil {
		return err
	}
	description := `Divisi "` + division.Name + `" dibuat`
	if division.ParentID != nil {
		description += " di bawah " + *division.ParentID
	}
	h.svc.logActivity(r.Context(), activity.Create, description)
	httpx.WriteSuccess(w, http.StatusCreated, division)
	return nil
}

func (h handler) updateDivision(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name     *string        `json:"name"`
		ParentID nullableString `json:"parent_id"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	patch := divisionPatch{ParentSet: body.ParentID.Set, ParentID: body.ParentID.Value}
	if body.Name != nil {
		name, err := cleanName(*body.Name)
		if err != nil {
			return err
		}
		patch.Name = &name
	}
	division, err := h.svc.UpdateDivision(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		return err
	}
	parent := "puncak"
	if division.ParentID != nil {
		parent = *division.ParentID
	}
	h.svc.logActivity(r.Context(), activity.Update,
		`Divisi "`+division.Name+`" diperbarui (induk: `+parent+`)`)
	httpx.WriteSuccess(w, http.StatusOK, division)
	return nil
}

func (h handler) changeDivisionVisibility(w http.ResponseWriter, r *http.Request) error {
	action := r.URL.Query().Get("action")
	division, err := h.svc.ChangeDivisionVisibility(r.Context(), r.PathValue("id"), action)
	if err != nil {
		return err
	}
	if action == "hide" {
		h.svc.logActivity(r.Context(), activity.Delete, `Divisi "`+division.Name+`" disembunyikan`)
		httpx.WriteSuccess(w, http.StatusOK, messageDTO{Message: "Divisi berhasil disembunyikan"})
		return nil
	}
	h.svc.logActivity(r.Context(), activity.Update, `Divisi "`+division.Name+`" ditampilkan kembali`)
	httpx.WriteSuccess(w, http.StatusOK, messageDTO{Message: "Divisi berhasil ditampilkan kembali"})
	return nil
}

func (h handler) hardDeleteDivision(w http.ResponseWriter, r *http.Request) error {
	deleted, err := h.svc.HardDeleteDivision(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Delete, `Divisi "`+deleted.Name+`" dihapus permanen`)
	httpx.WriteSuccess(w, http.StatusOK, messageDTO{Message: "Divisi berhasil dihapus permanen"})
	return nil
}
