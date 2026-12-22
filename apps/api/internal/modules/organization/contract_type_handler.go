package organization

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Page sizes of the lookups (api.md → List query): the default is 50 and the spec caps it at 100.
const lookupTake = 50

func (h handler) createContractType(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestContractTypeCreate
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.svc.CreateContractType(r.Context(), ContractTypeInput{
		Name: body.Name, Category: string(body.Category), DefaultMonths: body.DefaultMonths,
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

func (h handler) updateContractType(w http.ResponseWriter, r *http.Request) error {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	var body contract.RequestContractTypeUpdate
	// The generated field cannot tell an absent default_months from a null one: read the keys of the body too.
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &body) != nil || json.Unmarshal(raw, &keys) != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	_, set := keys["default_months"]
	in := ContractTypeUpdate{Name: body.Name, DefaultMonths: body.DefaultMonths, SetDefaultMonths: set, Active: body.Active}
	if body.Category != nil {
		category := string(*body.Category)
		in.Category = &category
	}
	out, err := h.svc.UpdateContractType(r.Context(), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) deleteContractType(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.DeleteContractType(r.Context(), r.PathValue("id")); err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.MessageResult{Message: "Jenis kontrak dihapus"})
	return nil
}

func (h handler) lookupContractTypes(w http.ResponseWriter, r *http.Request) error {
	q, err := readLookupQuery(r.URL.Query())
	if err != nil {
		return err
	}
	out, err := h.svc.LookupContractTypes(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// readLookupQuery reads page, take, and search. The validator checked the types and the bounds.
func readLookupQuery(values url.Values) (lookupQuery, error) {
	q := lookupQuery{Page: 1, Take: lookupTake}
	if n, err := strconv.ParseInt(values.Get("page"), 10, 32); err == nil {
		q.Page = int32(n)
	}
	if n, err := strconv.ParseInt(values.Get("take"), 10, 32); err == nil {
		q.Take = int32(n)
	}
	if err := httpx.CheckListWindow(int(q.Page), int(q.Take)); err != nil {
		return lookupQuery{}, err
	}
	q.Echo = contract.QueryEcho{"page": q.Page, "take": q.Take}
	if values.Has("search") {
		search := values.Get("search")
		q.Search = &search
		q.Echo["search"] = search
	}
	return q, nil
}
