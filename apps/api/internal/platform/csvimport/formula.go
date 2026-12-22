package csvimport

import (
	"strings"
	"unicode"
)

// CodeFormulaCharacter is the row issue code of the formula check (BR7).
const CodeFormulaCharacter = "FORMULA_CHARACTER"

// CheckFormula reports whether a cell breaks BR7: it starts with =, @, +, -, a tab, or a
// carriage return. It never assumes that the caller trimmed the cell: it also looks past
// leading white space. CheckRow lets a number or phone cell in a signed column start with
// + or -.
func CheckFormula(cell string) bool {
	if cell == "" {
		return false
	}
	if cell[0] == '\t' || cell[0] == '\r' {
		return true
	}
	rest := strings.TrimLeftFunc(cell, unicode.IsSpace)
	if rest == "" {
		return false
	}
	switch rest[0] {
	case '=', '@', '+', '-', '\t', '\r':
		return true
	}
	return false
}

// CheckRow runs the formula check on every cell and adds one FORMULA_CHARACTER issue per cell.
// A cell in a SignedColumns column may start with + or - when the whole cell is a number or a
// phone number. A module calls CheckRow first, then runs its own rules.
func CheckRow(t *Table, row Row, issues *Issues) {
	for i, cell := range row.Cells {
		if !CheckFormula(cell) {
			continue
		}
		if t.isSigned(i) && startsWithSign(cell) && isNumberOrPhone(cell) {
			continue
		}
		col := ""
		if i < len(t.Headers) {
			col = t.Headers[i]
		}
		issues.Add(Issue{Row: row.Number, Column: col, Code: CodeFormulaCharacter, Severity: SeverityError})
	}
}

func startsWithSign(cell string) bool {
	rest := strings.TrimLeftFunc(cell, unicode.IsSpace)
	return rest != "" && (rest[0] == '+' || rest[0] == '-')
}

// isNumberOrPhone is true for one optional sign, then digits, spaces, and . , - ( ), with at
// least one digit.
func isNumberOrPhone(cell string) bool {
	s := strings.TrimSpace(cell)
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
		// The sign must touch the value: a digit or an opening bracket follows it (BR7).
		if s == "" {
			return false
		}
		if first := s[0]; (first < '0' || first > '9') && first != '(' {
			return false
		}
	}
	digits := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == ' ', r == '.', r == ',', r == '-', r == '(', r == ')':
		default:
			return false
		}
	}
	return digits > 0
}
