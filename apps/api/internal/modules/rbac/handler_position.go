package rbac

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

func (h handler) listPositions(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	positions, err := h.svc.ListPositions(r.Context(), values.Get("include_system") == "true", optional(values, "search"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, positions)
	return nil
}

func (h handler) createPosition(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name          string `json:"name"`
		CrossDivision *bool  `json:"is_cross_division"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	name, err := cleanName(body.Name)
	if err != nil {
		return err
	}
	position, err := h.svc.CreatePosition(r.Context(), name, body.CrossDivision != nil && *body.CrossDivision)
	if err != nil {
		return err
	}
	rank := ""
	if position.Rank != nil {
		rank = strconv.Itoa(*position.Rank)
	}
	h.svc.logActivity(r.Context(), activity.Create, `Posisi "`+position.Name+`" dibuat (rank `+rank+`)`)
	httpx.WriteSuccess(w, http.StatusCreated, position)
	return nil
}

func (h handler) updatePosition(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name          *string `json:"name"`
		CrossDivision *bool   `json:"is_cross_division"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	patch := positionPatch{CrossDivision: body.CrossDivision}
	if body.Name != nil {
		name, err := cleanName(*body.Name)
		if err != nil {
			return err
		}
		patch.Name = &name
	}
	position, err := h.svc.UpdatePosition(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		return err
	}
	crossDivision := "tidak"
	if position.IsCrossDivision {
		crossDivision = "ya"
	}
	h.svc.logActivity(r.Context(), activity.Update,
		`Posisi "`+position.Name+`" diperbarui (lintas divisi: `+crossDivision+`)`)
	httpx.WriteSuccess(w, http.StatusOK, position)
	return nil
}

func (h handler) reorderPositions(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	if len(body.IDs) > maxPositionOrderIDs {
		return invalid("too_big", "Daftar posisi maksimal 500", "ids")
	}
	positions, err := h.svc.ReorderPositions(r.Context(), body.IDs)
	if err != nil {
		return err
	}
	names := make([]string, len(positions))
	for i, p := range positions {
		names[i] = p.Name
	}
	h.svc.logActivity(r.Context(), activity.Update, "Urutan rank posisi diubah: "+strings.Join(names, " > "))
	httpx.WriteSuccess(w, http.StatusOK, positions)
	return nil
}

func (h handler) deletePosition(w http.ResponseWriter, r *http.Request) error {
	deleted, err := h.svc.DeletePosition(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	h.svc.logActivity(r.Context(), activity.Delete, `Posisi "`+deleted.Name+`" dihapus`)
	httpx.WriteSuccess(w, http.StatusOK, messageDTO{Message: "Posisi berhasil dihapus"})
	return nil
}
