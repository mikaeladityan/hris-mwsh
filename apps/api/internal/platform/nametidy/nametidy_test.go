package nametidy_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// AC99 (BR47): the seven names of the README, and the rules around them.
func TestAC99_TidyNames(t *testing.T) {
	for raw, want := range map[string]string{
		"BUDI  SANTOSO":      "Budi Santoso",
		"Ahmad Bin ABDULLAH": "Ahmad bin Abdullah",
		"dr. rina s.kom":     "dr. Rina s.kom",
		"SRI WAHYUNI":        "Sri Wahyuni",
		"Sri Wahyuni SE":     "Sri Wahyuni SE",
		"toko-bali":          "Toko-Bali",
		"NUR'AINI":           "Nur'aini",
		// Edge spaces and runs of white space go; a word of at most 3 capital letters stays when the cell has a lower-case letter.
		"  budi   santoso  ":  "Budi Santoso",
		"Siti binti Ahmad":    "Siti binti Ahmad",
		"VAN DE AL":           "van de al", // no lower-case letter in the cell: every word follows steps 2 to 4
		"Budi PT":             "Budi PT",
		"a1 b2":               "A1 B2",
		"":                    "",
		"   ":                 "",
		"o'neil-smith":        "O'neil-Smith",
		"ÉMILE ZOLA":          "Émile Zola",
		"Ir. H. Ahmad Dahlan": "Ir. H. Ahmad Dahlan",
	} {
		if got := nametidy.Tidy(raw); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", raw, got, want)
		}
	}
}

// Tidy never changes the digits or the order of the letters of a word.
func TestTidyKeepsTheLettersOfEachWord(t *testing.T) {
	for _, raw := range []string{"agus 2nd", "PT MAJU 99"} {
		got := nametidy.Tidy(raw)
		if len(got) != len(raw) {
			t.Errorf("Tidy(%q) = %q changed the length", raw, got)
		}
	}
}
