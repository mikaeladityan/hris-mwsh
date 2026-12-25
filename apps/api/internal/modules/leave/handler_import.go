package leave

import (
	"errors"
	"mime"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// The adjustment upload routes (BR16 to BR18). The reader of the multipart body lives here, so the services stay free of
// net/http (routes → handler → service → store).

// importBodyLimit is the body cap of the preview route: the file limit plus the multipart framing (S06, S19).
const importBodyLimit = adjustImportMaxBytes + 64<<10

// UploadPaths are the exact paths with their own body limit above the global one. internal/app adds them to its list.
func UploadPaths() []string { return []string{basePath + "/adjustment-imports/preview"} }

// requireMultipart answers 415 for a preview that is not multipart/form-data.
func requireMultipart(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			httpx.WriteError(w, r, &httpx.AppError{
				Status: http.StatusUnsupportedMediaType, Class: "AppError", Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Gunakan Content-Type multipart/form-data",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// importTemplate sends the CSV template. It writes no activity line.
func (h handler) importTemplate(w http.ResponseWriter, _ *http.Request) error {
	return WriteAdjustImportTemplate(w)
}

// importPreview reads the upload with the limits of Settings, then gives the table and the reason to the importer. A bad
// file is 400 or 413 with the platform code. A row with an issue does not stop the preview. A preview stores a run, so the
// importer writes one activity line in the transaction that stores it (S02); the execute writes the summary line (BR18).
func (h handler) importPreview(w http.ResponseWriter, r *http.Request) error {
	limits, err := h.importer.Limits(r.Context())
	if err != nil {
		return err
	}
	table, fields, err := csvimport.ReadUpload(r, AdjustImportSpec(), limits, csvimport.UploadOptions{Fields: []string{"reason"}})
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return fe.AppError()
		}
		return err
	}
	out, err := h.importer.Preview(r.Context(), table, fields["reason"])
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

// importExecute queues a previewed run of the caller. The runner writes the activity line in its transaction.
func (h handler) importExecute(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestLeaveAdjustmentImportExecute
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	out, err := h.runner.Execute(r.Context(), body.ImportId)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, out)
	return nil
}

func (h handler) importStatus(w http.ResponseWriter, r *http.Request) error {
	out, err := h.importer.Status(r.Context(), r.PathValue("import_id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h handler) importHistory(w http.ResponseWriter, r *http.Request) error {
	out, err := h.importer.History(r.Context(), intQuery(r, "page"), intQuery(r, "take"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
