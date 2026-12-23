package organization

import (
	"errors"
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// importBodyLimit is the body cap of the preview route: the file limit plus the multipart framing (S06, S19).
const importBodyLimit = importMaxFileBytes + 64<<10

// importTemplate sends the CSV template (settings BR44). It writes no activity line.
func (h handler) importTemplate(w http.ResponseWriter, r *http.Request) error {
	tpl, err := h.svc.ContractTypeImportTemplate(r.Context())
	if err != nil {
		return err
	}
	return csvimport.ServeTemplate(w, tpl.Filename, tpl.Headers, tpl.Notes)
}

// importPreview reads the upload with the rules of the service, then gives the table to the service. The reader lives
// here so the service stays free of net/http (routes → handler → service → store).
func (h handler) importPreview(w http.ResponseWriter, r *http.Request) error {
	spec, limits, err := h.svc.ContractTypeImportRules(r.Context())
	if err != nil {
		return err
	}
	table, _, err := csvimport.ReadUpload(r, spec, limits, csvimport.UploadOptions{})
	if err != nil {
		var fe *csvimport.FileError
		if errors.As(err, &fe) {
			return fe.AppError()
		}
		return err
	}
	out, err := h.svc.PreviewContractTypeImport(r.Context(), table)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusCreated, out)
	return nil
}

// importExecute starts the job of a reviewed import (settings BR52, BR59).
func (h handler) importExecute(w http.ResponseWriter, r *http.Request) error {
	var body contract.RequestOrganizationImportExecute
	if err := decodeBody(r, &body); err != nil {
		return err
	}
	mode := ""
	if body.Mode != nil {
		mode = string(*body.Mode)
	}
	out, err := h.svc.ExecuteContractTypeImport(r.Context(), body.ImportId, mode)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusAccepted, out)
	return nil
}

// importStatus reads the progress and the result for the uploader (settings BR54).
func (h handler) importStatus(w http.ResponseWriter, r *http.Request) error {
	out, err := h.svc.ContractTypeImportStatus(r.Context(), r.PathValue("import_id"))
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}
