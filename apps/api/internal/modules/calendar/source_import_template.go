package calendar

import (
	"net/http"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// sourceImportTemplateFile is the file name of the template download (api.md endpoint 19).
const sourceImportTemplateFile = "template-sumber-hari-libur.csv"

// sourceImportNoteRows are the rows after the header. The reader skips every row that starts with `#`, so an
// unedited template has no data row (calendar BR50).
var sourceImportNoteRows = [][]string{
	{"#PETUNJUK", "Baris yang diawali tanda # dilewati. Isi satu hari pada setiap baris. KIND: NATIONAL_HOLIDAY atau COLLECTIVE_LEAVE."},
	{"#2027-03-11", "NATIONAL_HOLIDAY", "Contoh Libur Nasional"},
}

// writeSourceImportTemplate sends the template: the BOM, CRLF, the header row, and the note rows (BR50, BR51).
func writeSourceImportTemplate(w http.ResponseWriter) error {
	return csvimport.ServeTemplate(w, sourceImportTemplateFile, sourceImportHeaders, sourceImportNoteRows)
}
