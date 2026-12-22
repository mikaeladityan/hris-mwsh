package calendar

import (
	"errors"
	"mime"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// importUploadError maps a platform file error to its 400 or 413 body. Any other error passes on.
func importUploadError(err error) error {
	var fe *csvimport.FileError
	if errors.As(err, &fe) {
		return fe.AppError()
	}
	return err
}

// requireMultipart answers 415 for a body that is not multipart, before the validator reads it.
func requireMultipart(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			httpx.WriteError(w, r, &httpx.AppError{Status: http.StatusUnsupportedMediaType, Class: "AppError", Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Gunakan Content-Type multipart/form-data"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// getSourceImportTemplate sends the CSV template (endpoint 19). It writes no activity line.
func (h handler) getSourceImportTemplate(w http.ResponseWriter, _ *http.Request) error {
	return writeSourceImportTemplate(w)
}

// getSourceImportConfig answers the columns and the fixed limits (endpoint 25).
func (h handler) getSourceImportConfig(w http.ResponseWriter, _ *http.Request) error {
	httpx.WriteSuccess(w, http.StatusOK, SourceImportConfig())
	return nil
}

// previewSourceImport reads the file with the platform reader, checks every row, and stores the run (endpoint 26).
// It makes no outbound call.
func (h handler) previewSourceImport(w http.ResponseWriter, r *http.Request) error {
	table, _, err := csvimport.ReadUpload(r, sourceImportSpec(), sourceImportLimits(), csvimport.UploadOptions{})
	if err != nil {
		return importUploadError(err)
	}
	preview, err := h.svc.PreviewSourceImport(r.Context(), table)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, preview)
	return nil
}
