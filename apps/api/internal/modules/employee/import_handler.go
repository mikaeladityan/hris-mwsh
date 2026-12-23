package employee

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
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

// importUpload is POST /import/batches: the multipart field `file`, and for a Talenta file `company_code` and
// `work_arrangement` (BR45). The service checks the size, the type, the headers, and the row cap in that order.
func (h handler) importUpload(w http.ResponseWriter, r *http.Request) error {
	if err := r.ParseMultipartForm(importUploadBodyLimit); err != nil { //nolint:gosec // BodyLimit caps the body before this call
		var app *httpx.AppError
		if errors.As(err, &app) {
			return app
		}
		return httpx.BadRequest("Berkas impor tidak terbaca", CodeImportFileInvalid)
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	headers := r.MultipartForm.File["file"]
	if len(headers) == 0 {
		return httpx.BadRequest("Berkas impor tidak ditemukan pada field file", CodeImportFileInvalid)
	}
	f, err := headers[0].Open()
	if err != nil {
		return httpx.BadRequest("Berkas impor tidak terbaca", CodeImportFileInvalid)
	}
	defer func() { _ = f.Close() }()
	// One byte over the limit is enough for the service to answer 413 without reading more.
	data, err := io.ReadAll(io.LimitReader(f, ImportMaxFileBytes+1))
	if err != nil {
		return httpx.BadRequest("Berkas impor tidak terbaca", CodeImportFileInvalid)
	}
	out, err := h.svc.StageImport(r.Context(), StageImportInput{
		File:            data,
		CompanyCode:     r.FormValue("company_code"),
		WorkArrangement: r.FormValue("work_arrangement"),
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
