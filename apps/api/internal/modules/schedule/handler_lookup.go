package schedule

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// lookupEmployees is GET /lookups/employees: the employees of the access list for the assignment panel.
func (h handler) lookupEmployees(w http.ResponseWriter, r *http.Request) error {
	page, take, err := pageOf(r, defaultTake)
	if err != nil {
		return err
	}
	q := LookupQuery{Page: page, Take: min(take, maxLookup), Search: strings.TrimSpace(r.URL.Query().Get("search"))}
	q.Echo = contract.QueryEcho{"page": q.Page, "take": q.Take}
	if q.Search != "" {
		q.Echo["search"] = q.Search
	}
	out, err := h.svc.LookupEmployees(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
