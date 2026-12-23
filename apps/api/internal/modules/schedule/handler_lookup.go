package schedule

import (
	"net/http"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// lookupPatternDefaults is GET /lookups/pattern-defaults: the Settings defaults of the quick form (BR59).
func (h handler) lookupPatternDefaults(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.PatternDefaults(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// lookupStartDate is GET /lookups/start-date: the earliest start date and the own primary location (BR55, BR57). It
// needs no key: the answer holds the own data only.
func (h handler) lookupStartDate(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.StartDate(r.Context(), r.URL.Query().Get("company_id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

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
