package employee

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The import handlers (plan T15). They decode the request, call the service of the import, and write the envelope.
// A handler runs after authenticate, requireActive, the permission check, and the request validator.

// importUploadBodyLimit is the limit of the multipart body: the file limit of BR24 plus the multipart envelope (S06).
const importUploadBodyLimit = ImportMaxFileBytes + 1<<20

// importConfig is GET /import/config.
func (h handler) importConfig(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.ImportConfig(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// importTemplate is GET /import/template: a CSV file, not the JSON envelope (BR27).
func (h handler) importTemplate(w http.ResponseWriter, r *http.Request) error {
	file, err := h.svc.ImportTemplateFile(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="template-impor-karyawan.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file)
	return nil
}

// importUploadFields are the text fields that travel with the file: the two Talenta parameters (BR45, BR60). Any other
// field, a repeated field, or a second file answers 400 IMPORT_FILE_INVALID (AB41).
var importUploadFields = []string{"company_code", "work_arrangement"}

// importUpload is POST /import/batches: the multipart field `file`, and for a Talenta file `company_code` and
// `work_arrangement` (BR45). `csvimport.ReadUpload` checks the size, the type, the columns and cells, the header, and
// the row limit in that order (BR60). A refused file answers the platform body with its fixed status (BR61).
func (h handler) importUpload(w http.ResponseWriter, r *http.Request) error {
	spec, limits, err := h.svc.ImportFileRules(r.Context())
	if err != nil {
		return err
	}
	table, fields, err := csvimport.ReadUpload(r, spec, limits, csvimport.UploadOptions{Fields: importUploadFields})
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return fe.AppError()
		}
		return err
	}
	out, err := h.svc.StageImport(r.Context(), StageImportInput{
		Table:           table,
		CompanyCode:     fields["company_code"],
		WorkArrangement: fields["work_arrangement"],
	})
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

// importList is GET /import/batches. The validator checked the types, the enums, and the bounds of the query.
func (h handler) importList(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	q := ImportBatchQuery{
		Page: 1, Take: listTake, Status: values.Get("status"), UploaderMe: values.Get("uploader") == "me",
		SortBy: "created_at", SortOrder: "desc",
	}
	q.Page, q.Take = pageAndTake(values.Get("page"), values.Get("take"), q.Page, q.Take)
	if v := values.Get("sortBy"); v != "" {
		q.SortBy = v
	}
	if v := values.Get("sortOrder"); v != "" {
		q.SortOrder = v
	}
	q.Echo = contract.QueryEcho{"page": q.Page, "take": q.Take, "sortBy": q.SortBy, "sortOrder": q.SortOrder}
	if q.Status != "" {
		q.Echo["status"] = q.Status
	}
	if q.UploaderMe {
		q.Echo["uploader"] = "me"
	}
	out, err := h.svc.ListImportBatches(r.Context(), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// importGet is GET /import/batches/{id}.
func (h handler) importGet(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.ImportBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// importRows is GET /import/batches/{id}/rows. The only sort key is row_number.
func (h handler) importRows(w http.ResponseWriter, r *http.Request) error {
	values := r.URL.Query()
	q := ImportRowQuery{Page: 1, Take: listTake, Tab: "all", SortOrder: "asc"}
	q.Page, q.Take = pageAndTake(values.Get("page"), values.Get("take"), q.Page, q.Take)
	if v := strings.TrimSpace(values.Get("state")); v != "" {
		q.Tab = v
	}
	if v := values.Get("sortOrder"); v != "" {
		q.SortOrder = v
	}
	q.Echo = contract.QueryEcho{"page": q.Page, "take": q.Take, "state": q.Tab, "sortBy": "row_number", "sortOrder": q.SortOrder}
	out, err := h.svc.ListImportRows(r.Context(), r.PathValue("id"), q)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

// pageAndTake reads the page and the take of a query; a value that is absent keeps its default.
func pageAndTake(page, take string, defaultPage, defaultTake int32) (int32, int32) {
	if n, err := strconv.ParseInt(page, 10, 32); err == nil {
		defaultPage = int32(n)
	}
	if n, err := strconv.ParseInt(take, 10, 32); err == nil {
		defaultTake = int32(n)
	}
	return defaultPage, defaultTake
}
