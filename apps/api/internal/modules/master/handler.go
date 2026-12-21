package master

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

const defaultTake = 20

type handler struct{ pool *pgxpool.Pool }

// listQuery is the validated query of the list. The request validator checked the types and the bounds.
type listQuery struct {
	search string
	page   int
	take   int
}

// parseListQuery reads the query and applies the defaults and the trim of the TypeScript schema.
// It answers 422 on the page when the end row passes the list window (ADR 0013).
func parseListQuery(r *http.Request) (listQuery, error) {
	values := r.URL.Query()
	q := listQuery{search: strings.TrimSpace(values.Get("search")), page: 1, take: defaultTake}
	if v := values.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return q, httpx.Validation("Validasi gagal", []map[string]any{{"code": "invalid_type", "path": []any{"page"}, "message": "Harus berupa angka"}})
		}
		q.page = n
	}
	if v := values.Get("take"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return q, httpx.Validation("Validasi gagal", []map[string]any{{"code": "invalid_type", "path": []any{"take"}, "message": "Harus berupa angka"}})
		}
		q.take = n
	}
	return q, httpx.CheckListWindow(q.page, q.take)
}

func (q listQuery) echo(present bool) contract.QueryEcho {
	echo := contract.QueryEcho{"page": q.page, "take": q.take}
	if present {
		echo["search"] = q.search
	}
	return echo
}

func (h *handler) listUsers(w http.ResponseWriter, r *http.Request) error {
	q, err := parseListQuery(r)
	if err != nil {
		return err
	}
	items, total, err := listMasterUsers(r.Context(), h.pool, q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseMasterUserList{
		Items: items, Page: q.page, Take: q.take, Total: total, Query: q.echo(r.URL.Query().Has("search")),
	})
	return nil
}
