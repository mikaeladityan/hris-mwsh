package employee

import (
	"bytes"
	"encoding/csv"
	"fmt"
)

// The marks of the second row of the template (BR27).
const (
	importMarkRequired = "WAJIB"
	importMarkOptional = "OPSIONAL"
)

// BuildImportTemplate returns the CSV template (BR27, decision D-E of the employee README): the header row of the
// column list, a mark row that says for each column whether it is required, and an example row with made-up
// values. The first cell of each comment row is "#" followed by the value of the first column (`#WAJIB`, `#MDL`),
// so the parser skips both rows (BR24). A column is required when the list says so or when settingsFields, the
// Settings list `employee.required_fields`, names it (BR9). The lines end with CRLF.
//
// The function is pure and reads the one column list (BR26, AC53): a column added to the list is in the template
// with no other change.
func BuildImportTemplate(settingsFields []string) []byte {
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

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	for _, record := range [][]string{ImportHeader(), marks, examples} {
		if err := w.Write(record); err != nil {
			// A bytes.Buffer never fails to write.
			panic(fmt.Sprintf("employee import: write the template: %v", err))
		}
	}
	w.Flush()
	return buf.Bytes()
}
