package employee

// The marks of the second row of the template (BR27).
const (
	importMarkRequired = "WAJIB"
	importMarkOptional = "OPSIONAL"
)

// importTemplateFilename is the file name of the template download (BR62).
const importTemplateFilename = "template-impor-karyawan.csv"

// BuildImportTemplate returns the rows of the CSV template (BR27, BR62, decision D-E of the employee README): the
// header row of the column list, and two note rows. The first note row says for each column whether it is required.
// The second note row is an example with made-up values. The first cell of each note row is "#" followed by the value
// of the first column (`#WAJIB`, `#MDL`), so the reader skips both rows (BR24). A column is required when the list says
// so or when settingsFields, the Settings list `employee.required_fields`, names it (BR9).
//
// The handler gives both results to `csvimport.ServeTemplate`, which writes the BOM, the CRLF line ends, and the
// headers of the response (BR62). The function is pure and reads the one column list (BR26, AC53): a column added to
// the list is in the template with no other change.
func BuildImportTemplate(settingsFields []string) (headers []string, noteRows [][]string) {
	marks := make([]string, len(importColumns))
	examples := make([]string, len(importColumns))
	for i, c := range importColumns {
		marks[i] = importMarkOptional
		if ImportColumnRequired(c, settingsFields) {
			marks[i] = importMarkRequired
		}
		examples[i] = c.Example
	}
	marks[0] = "#" + marks[0]
	examples[0] = "#" + examples[0]
	return ImportHeader(), [][]string{marks, examples}
}
