package csvimport

import "strings"

// Spec names the columns of one import. A header matches without case and without outer
// spaces. Table.Headers then holds the canonical name from the Spec.
type Spec struct {
	Required []string
	Optional []string
	// SignedColumns names the number and phone columns where a leading + or - is allowed (BR7).
	SignedColumns []string
	// AllowUnknown keeps a header that is not in Required or Optional (BR4).
	AllowUnknown bool
	// Choose lets a module with two file formats pick its Spec from the header (BR28). Read calls it
	// once, at the header line, with the trimmed header cells and before the header match. When it
	// returns true, the returned Spec replaces this Spec for the header match and for the rows,
	// including its SignedColumns. When it returns false, or when it is nil, this Spec applies.
	// The returned Spec's own Choose is ignored.
	Choose func(header []string) (Spec, bool)
}

// Row is one data row. Number is the source line of the file (BR6). Cells hold the trimmed
// values: Read trims every cell before it stores it, so the formula check sees the trimmed
// value (BR7).
type Row struct {
	Number int
	Cells  []string
}

// Table is the result of Read.
type Table struct {
	// Headers hold the canonical names in file order.
	Headers   []string
	Rows      []Row
	Separator rune

	signed map[string]bool
}

// Col returns the index of a header, matched without case, or -1.
func (t *Table) Col(name string) int {
	for i, h := range t.Headers {
		if strings.EqualFold(h, strings.TrimSpace(name)) {
			return i
		}
	}
	return -1
}

// isSigned reports whether the column at index i is a declared number or phone column.
func (t *Table) isSigned(i int) bool {
	return i >= 0 && i < len(t.Headers) && t.signed[strings.ToUpper(t.Headers[i])]
}
