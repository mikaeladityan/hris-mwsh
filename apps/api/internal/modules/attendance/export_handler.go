package attendance

import (
	"net/http"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// exportQuery reads the range and the division. The permission check and the validator ran before. The CSV is the only
// format, so a `format` parameter with any value is refused (AC40).
func exportQuery(r *http.Request) (from, until time.Time, divisionID string, err error) {
	q := r.URL.Query()
	if q.Has("format") {
		return from, until, "", errValidation("format_unsupported", "Hanya format CSV yang tersedia", "format")
	}
	from, errFrom := time.Parse(time.DateOnly, q.Get("from"))
	until, errUntil := time.Parse(time.DateOnly, q.Get("until"))
	if errFrom != nil {
		return from, until, "", errValidation("date_format", "Tanggal harus berformat YYYY-MM-DD", "from")
	}
	if errUntil != nil {
		return from, until, "", errValidation("date_format", "Tanggal harus berformat YYYY-MM-DD", "until")
	}
	return from, until, q.Get("division_id"), nil
}

func (h handler) exportCSV(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	from, until, divisionID, err := exportQuery(r)
	if err != nil {
		return err
	}
	file, err := h.svc.exportCSV(r.Context(), user, from, until, divisionID)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="data-absensi-`+from.Format(time.DateOnly)+`-sampai-`+until.Format(time.DateOnly)+`.csv"`)
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(file) //nolint:gosec // text/csv with an attachment disposition, escaped cells, never rendered as HTML
	return err
}

func (h handler) exportPrint(w http.ResponseWriter, r *http.Request) error {
	user, err := requestUser(r.Context())
	if err != nil {
		return err
	}
	from, until, divisionID, err := exportQuery(r)
	if err != nil {
		return err
	}
	out, err := h.svc.exportPrint(r.Context(), user, from, until, divisionID)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
