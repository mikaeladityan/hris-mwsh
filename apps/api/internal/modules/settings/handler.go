package settings

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// handler decodes the request, calls the service, and writes the envelope. The service writes the
// activity log entry of a mutation in its transaction (S02). A handler runs after authenticate,
// requireActive, the permission check, and the request validator (internal/modules/doc.go), so its
// input already has the shape of the contract.
type handler struct{ svc *Service }

// Page sizes of the lists: master data lists 50, scope targets and lookups 20 (api.md → List query).
const (
	masterDataTake = 50
	lookupTake     = 20
)

// decodeBody reads the JSON body. The validator already checked it, so a failure here is a 400.
func decodeBody(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return httpx.HTTPException(http.StatusBadRequest, "Malformed JSON in request body")
	}
	return nil
}

// pageParams reads page and take. The contract checked the type and the bounds.
func pageParams(values url.Values, defaultTake int32) (page, take int32, err error) {
	page, take = 1, defaultTake
	if n, parseErr := strconv.ParseInt(values.Get("page"), 10, 32); parseErr == nil {
		page = int32(n)
	}
	if n, parseErr := strconv.ParseInt(values.Get("take"), 10, 32); parseErr == nil {
		take = int32(n)
	}
	return page, take, httpx.CheckListWindow(int(page), int(take))
}

// optional returns the value of a query parameter that is present, else nil.
func optional(values url.Values, key string) *string {
	if !values.Has(key) {
		return nil
	}
	v := values.Get(key)
	return &v
}

// readListQuery reads the paging and the filters that the list names, and builds the echo.
func readListQuery(r *http.Request, defaultTake int32, filters ...string) (listQuery, error) {
	values := r.URL.Query()
	page, take, err := pageParams(values, defaultTake)
	if err != nil {
		return listQuery{}, err
	}
	q := listQuery{Page: page, Take: take, Echo: contract.QueryEcho{"page": page, "take": take}}
	for _, key := range filters {
		v := optional(values, key)
		if v == nil {
			continue
		}
		q.Echo[key] = *v
		switch key {
		case "search":
			q.Search = v
		case "company_id":
			q.CompanyID = v
		case "active":
			active := *v == "true"
			q.Active = &active
			q.Echo[key] = active
		}
	}
	return q, nil
}
