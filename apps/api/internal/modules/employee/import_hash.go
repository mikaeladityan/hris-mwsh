package employee

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
)

// importContentHash is the content hash of the staged rows (api.md): the SHA-256 of the JSON of the tuples
// [row number, the 27 raw cells as JSON strings or null], one tuple per row in row order, cells in the order of the
// spec enum EmployeeImportColumn (the order of importColumns). The staging stores it; the publish recomputes it from
// the stored rows and compares it (BR31, BR33). Both callers build the same tuples, so both get the same bytes.
func importContentHash(tuples [][]any) string {
	raw, err := json.Marshal(tuples)
	if err != nil {
		// Strings, nulls, and numbers always marshal.
		panic(fmt.Sprintf("employee import: marshal the hash tuples: %v", err))
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// importContentHashOfStored hashes the rows that ListImportRowCells read: each row holds its 27 cells as a JSON array.
func importContentHashOfStored(rows []store.ListImportRowCellsRow) (string, error) {
	tuples := make([][]any, 0, len(rows))
	for _, r := range rows {
		var cells []any
		if err := json.Unmarshal(r.Cells, &cells); err != nil {
			return "", fmt.Errorf("employee import: read the cells of row %d: %w", r.RowNumber, err)
		}
		if len(cells) != len(importColumns) {
			return "", fmt.Errorf("employee import: row %d has %d cells, want %d", r.RowNumber, len(cells), len(importColumns))
		}
		tuples = append(tuples, append([]any{r.RowNumber}, cells...))
	}
	return importContentHash(tuples), nil
}
