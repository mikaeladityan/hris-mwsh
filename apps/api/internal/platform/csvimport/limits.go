// Package csvimport reads, checks, and writes the CSV files of the HRIS imports.
//
// It holds only what two or more imports share: the limits, the safe reader, the
// formula check, the row issue list, and the template writer. Module columns, row rules,
// and database writes stay in the module (docs/modules/import-platform/README.md BR1).
// The package imports no module (A08).
package csvimport

import (
	"errors"
	"fmt"
)

const (
	// CeilingBytes is the largest MaxBytes a module may set (BR2).
	CeilingBytes int64 = 10 << 20
	// CeilingRows is the largest MaxRows a module may set (BR2).
	CeilingRows = 5000
	// MaxColumns is the most columns a file may have (BR2).
	MaxColumns = 100
	// MaxCellBytes is the most bytes one cell may have (BR2).
	MaxCellBytes = 4096
)

// Limits holds the business limits of one import. The values come from the Settings
// parameters of the module (BR17).
type Limits struct {
	MaxBytes int64
	MaxRows  int
}

// Check fails when a value is zero, negative, or above its platform ceiling. A module calls
// it at start-up or when it loads its parameters. The failure is a programmer error, not a
// user error: it is never a *FileError (AB6).
func (l Limits) Check() error {
	if l.MaxBytes <= 0 || l.MaxBytes > CeilingBytes {
		return fmt.Errorf("csvimport: MaxBytes %d must be between 1 and %d", l.MaxBytes, CeilingBytes)
	}
	if l.MaxRows <= 0 || l.MaxRows > CeilingRows {
		return fmt.Errorf("csvimport: MaxRows %d must be between 1 and %d", l.MaxRows, CeilingRows)
	}
	return nil
}

var errNilSource = errors.New("csvimport: nil source")
