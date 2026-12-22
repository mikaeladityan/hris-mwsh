package settings

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// ---- Companies ------------------------------------------------------------------------------------

func (h handler) listCompanies(w http.ResponseWriter, r *http.Request) error {
	q, err := readListQuery(r, masterDataTake, "search", "active")
	if err != nil {
		return err
	}
	out, err := h.svc.ListCompanies(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createCompany(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsCompanyCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CreateCompany(r.Context(), companyCreate{Code: body.Code, LegalName: body.LegalName, IdempotencyKey: body.IdempotencyKey})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) updateCompany(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsCompanyUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.UpdateCompany(r.Context(), r.PathValue("id"), companyUpdate{LegalName: body.LegalName, Active: body.Active})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) deleteCompany(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.DeleteCompany(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- Locations ------------------------------------------------------------------------------------

func (h handler) listLocations(w http.ResponseWriter, r *http.Request) error {
	q, err := readListQuery(r, masterDataTake, "search", "company_id", "active")
	if err != nil {
		return err
	}
	out, err := h.svc.ListLocations(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createLocation(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsLocationCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CreateLocation(r.Context(), locationCreate{
		CompanyID: body.CompanyId, Code: body.Code, Name: body.Name, LocationTypeID: body.LocationTypeId,
		TimeZone: body.TimeZone, IdempotencyKey: body.IdempotencyKey,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) updateLocation(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsLocationUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.UpdateLocation(r.Context(), r.PathValue("id"), locationUpdate{
		Name: body.Name, LocationTypeID: body.LocationTypeId, TimeZone: body.TimeZone, Active: body.Active,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) deleteLocation(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.DeleteLocation(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- Reference lists ------------------------------------------------------------------------------

func (h handler) listReferenceItems(w http.ResponseWriter, r *http.Request) error {
	q, err := readListQuery(r, masterDataTake, "search", "active")
	if err != nil {
		return err
	}
	out, err := h.svc.ListReferenceItems(r.Context(), r.PathValue("kind"), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) createReferenceItem(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsReferenceItemCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CreateReferenceItem(r.Context(), r.PathValue("kind"), referenceItemCreate{
		Code: body.Code, Name: body.Name, SortOrder: body.SortOrder, IdempotencyKey: body.IdempotencyKey,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) updateReferenceItem(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestSettingsReferenceItemUpdate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.UpdateReferenceItem(r.Context(), r.PathValue("kind"), r.PathValue("id"), referenceItemUpdate{
		Name: body.Name, SortOrder: body.SortOrder, Active: body.Active,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) deleteReferenceItem(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.DeleteReferenceItem(r.Context(), r.PathValue("kind"), r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- Lookups --------------------------------------------------------------------------------------

func (h handler) lookupCompanies(w http.ResponseWriter, r *http.Request) error {
	q, err := readListQuery(r, lookupTake, "search")
	if err != nil {
		return err
	}
	out, err := h.svc.LookupCompanies(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) lookupLocations(w http.ResponseWriter, r *http.Request) error {
	q, err := readListQuery(r, lookupTake, "search", "company_id")
	if err != nil {
		return err
	}
	out, err := h.svc.LookupLocations(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) lookupReferenceItems(w http.ResponseWriter, r *http.Request) error {
	q, err := readListQuery(r, lookupTake, "search")
	if err != nil {
		return err
	}
	out, err := h.svc.LookupReferenceItems(r.Context(), r.PathValue("kind"), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
