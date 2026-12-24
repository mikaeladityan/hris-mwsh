package employee

import (
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// ImportValueKind names one of the four fixed lists of the import (BR45, BR49).
type ImportValueKind int

const (
	ValueReligion ImportValueKind = iota
	ValueGender
	ValueMarital
	ValueBlood
)

// importValueTable is the value table of BR45: the stored value and the texts that map to it. The match ignores
// case, edge spaces, and double spaces. The lists are fixed in code, like the gender (no hard-coded business value).
var importValueTable = map[ImportValueKind]map[string][]string{
	ValueReligion: {
		"ISLAM":     {"islam", "muslim", "moslem"},
		"CHRISTIAN": {"kristen", "protestan", "christian", "protestant"},
		"CATHOLIC":  {"katolik", "catholic"},
		"HINDU":     {"hindu"},
		"BUDDHIST":  {"buddha", "budha", "buddhist"},
		"CONFUCIAN": {"konghucu", "khonghucu", "confucius", "confucian"},
		"OTHERS":    {"lainnya", "other", "others"},
	},
	ValueGender: {
		"MALE":   {"laki-laki", "laki laki", "pria", "male"},
		"FEMALE": {"perempuan", "wanita", "female"},
	},
	ValueMarital: {
		"SINGLE":   {"belum menikah", "belum kawin", "lajang", "single"},
		"MARRIED":  {"menikah", "kawin", "married"},
		"DIVORCED": {"cerai hidup", "divorced"},
		"WIDOWED":  {"cerai mati", "widow", "widower", "widowed"},
	},
}

// importValueIndex inverts the table once: kind, normalized text -> stored value.
var importValueIndex = func() map[ImportValueKind]map[string]string {
	out := map[ImportValueKind]map[string]string{}
	for kind, values := range importValueTable {
		out[kind] = map[string]string{}
		for stored, texts := range values {
			for _, text := range texts {
				out[kind][text] = stored
			}
		}
	}
	return out
}()

// normalizeImportText trims, collapses white space, and lower-cases a cell for the match of the value table.
func normalizeImportText(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// MapImportValue maps a cell text to the stored value of a fixed list (BR45). An empty text is no value and no
// problem: it returns "" and true. A text that matches no entry returns "" and false: the caller makes a WARNING
// and the field stays empty. The blood type takes A, B, AB, or O and drops one trailing plus or minus.
func MapImportValue(kind ImportValueKind, text string) (string, bool) {
	t := normalizeImportText(text)
	if t == "" {
		return "", true
	}
	if kind == ValueBlood {
		t = strings.TrimRight(t, "+-")
		switch t {
		case "a", "b", "ab", "o":
			return strings.ToUpper(t), true
		}
		return "", false
	}
	stored, ok := importValueIndex[kind][t]
	return stored, ok
}

// ImportTidy holds what the preview shows and the publish writes for one row: the tidied text (BR47), the values
// mapped to the fixed lists (BR45, an empty string when there is none), and the upper-case employee number (BR42).
// The raw cells stay in the row.
type ImportTidy struct {
	FullName, PreferredName, BirthPlace, Position string
	Gender, Religion, MaritalStatus, BloodType    string
	EmployeeNumber                                string
}

// TidyImportRow tidies the four text columns with the rules that the upload read from Settings (BR47, BR77), and
// maps the four lists of a raw row. It changes no cell.
func TidyImportRow(row ImportRow, rules nametidy.Rules) ImportTidy {
	gender, _ := MapImportValue(ValueGender, row.Value(contract.EmployeeImportColumnGender))
	religion, _ := MapImportValue(ValueReligion, row.Value(contract.EmployeeImportColumnReligion))
	marital, _ := MapImportValue(ValueMarital, row.Value(contract.EmployeeImportColumnMaritalStatus))
	blood, _ := MapImportValue(ValueBlood, row.Value(contract.EmployeeImportColumnBloodType))
	return ImportTidy{
		FullName:       nametidy.Tidy(row.Value(contract.EmployeeImportColumnFullName), rules),
		PreferredName:  nametidy.Tidy(row.Value(contract.EmployeeImportColumnPreferredName), rules),
		BirthPlace:     nametidy.Tidy(row.Value(contract.EmployeeImportColumnBirthPlace), rules),
		Position:       nametidy.Tidy(row.Value(contract.EmployeeImportColumnPosition), rules),
		Gender:         gender,
		Religion:       religion,
		MaritalStatus:  marital,
		BloodType:      blood,
		EmployeeNumber: normalizeFileNumber(row.Value(contract.EmployeeImportColumnEmployeeNumber)),
	}
}
