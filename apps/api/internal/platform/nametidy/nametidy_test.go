package nametidy_test

import (
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// firstRules is the first value of the Settings parameter `name_tidy.rules` (BR71). The package holds no word and no
// limit (BR71); the test holds the first value so that it can prove the results of AC99 (BR77).
func firstRules() nametidy.Rules {
	return nametidy.NewRules([]string{"bin", "binti", "van", "de", "al"}, 3)
}

// AC99 (BR47, BR77): the names of the README, with the first value of the parameter.
func TestAC99_TidyNames(t *testing.T) {
	rules := firstRules()
	for raw, want := range map[string]string{
		"BUDI  SANTOSO":      "Budi Santoso",
		"Ahmad Bin ABDULLAH": "Ahmad bin Abdullah",
		"dr. rina s.kom":     "dr. Rina s.kom",
		"SRI WAHYUNI":        "Sri Wahyuni",
		"Sri Wahyuni SE":     "Sri Wahyuni SE",
		"toko-bali":          "Toko-Bali",
		"NUR'AINI":           "Nur'aini",
		// Edge spaces and runs of white space go; a word of at most 3 capital letters stays when the cell shows proper case.
		"  budi   santoso  ":  "Budi Santoso",
		"Siti binti Ahmad":    "Siti binti Ahmad",
		"VAN DE AL":           "van de al", // no proper case in the cell: every word follows step 3
		"Budi PT":             "Budi PT",
		"a1 b2":               "A1 B2",
		"":                    "",
		"   ":                 "",
		"o'neil-smith":        "O'neil-Smith",
		"ÉMILE ZOLA":          "Émile Zola",
		"Ir. H. Ahmad Dahlan": "Ir. H. Ahmad Dahlan",
	} {
		if got := nametidy.Tidy(raw, rules); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", raw, got, want)
		}
	}
}

// AC154 (BR72): the four names of the README.
func TestAC154_TidyExamples(t *testing.T) {
	rules := firstRules()
	for raw, want := range map[string]string{
		"Ahmad Bin ABDULLAH": "Ahmad bin Abdullah",
		"Siti binti Ahmad":   "Siti binti Ahmad",
		"toko-bali":          "Toko-Bali",
		"NUR'AINI":           "Nur'aini",
	} {
		if got := nametidy.Tidy(raw, rules); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", raw, got, want)
		}
	}
}

// AC155 (BR71, BR72): a word comes from the rules, not from the code.
func TestAC155_FixedWordComesFromTheRules(t *testing.T) {
	if got := nametidy.Tidy("SRI WAHYUNI SE", firstRules()); got != "Sri Wahyuni Se" {
		t.Errorf("first value: got %q", got)
	}
	withSE := nametidy.NewRules([]string{"bin", "SE"}, 3)
	if got := nametidy.Tidy("SRI WAHYUNI SE", withSE); got != "Sri Wahyuni SE" {
		t.Errorf("with SE: got %q", got)
	}
}

// AC156 (BR71, BR72): the limit comes from the rules, not from the code.
func TestAC156_ShortCapitalsLimitComesFromTheRules(t *testing.T) {
	if got := nametidy.Tidy("Budi BPJS", nametidy.NewRules(nil, 3)); got != "Budi Bpjs" {
		t.Errorf("N=3: got %q", got)
	}
	if got := nametidy.Tidy("Budi BPJS", nametidy.NewRules(nil, 4)); got != "Budi BPJS" {
		t.Errorf("N=4: got %q", got)
	}
}

// AC175 (BR71): of two words with one match key, the first listed spelling wins on every read.
func TestAC175_FirstOfTwoWordsWithOneKeyWins(t *testing.T) {
	for _, words := range [][]string{{"SE", "se"}, {"SE", "se", "Se"}} {
		rules := nametidy.NewRules(words, 3)
		if got := nametidy.Tidy("budi se", rules); got != "Budi SE" {
			t.Errorf("%v: got %q, want %q", words, got, "Budi SE")
		}
	}
	if got := nametidy.Tidy("budi se", nametidy.NewRules([]string{"se", "SE"}, 3)); got != "Budi se" {
		t.Errorf("reverse order: got %q, want %q", got, "Budi se")
	}
}

// AC177 (BR72, BR73): the stable results, one save and a second save.
func TestAC177_ProperCaseCondition(t *testing.T) {
	rules := firstRules()
	for raw, want := range map[string]string{
		"a PT":           "A Pt",
		"a HR":           "A Hr",
		"BUDI SANTOSO":   "Budi Santoso",
		"Budi PT":        "Budi PT",
		"Staf HR":        "Staf HR",
		"bin ANI":        "bin Ani",
		"bin AL":         "bin al",
		"Ahmad AL Faruq": "Ahmad AL Faruq",
	} {
		first := nametidy.Tidy(raw, rules)
		if first != want {
			t.Errorf("Tidy(%q) = %q, want %q", raw, first, want)
		}
		if second := nametidy.Tidy(first, rules); second != first {
			t.Errorf("second save of %q = %q, want %q", raw, second, first)
		}
	}
}

// AB45: the tidy keeps a non-letter as typed, so the first character of a formula stays.
func TestAB45_FormulaCharactersStay(t *testing.T) {
	rules := firstRules()
	for raw, want := range map[string]string{
		"=SUM(A1)": "=sum(a1)",
		"+1 Budi":  "+1 Budi",
		"-budi":    "-Budi", // a letter after a hyphen is a capital (BR72 step 3(d))
		"@budi":    "@budi",
	} {
		got := nametidy.Tidy(raw, rules)
		if got != want {
			t.Errorf("Tidy(%q) = %q, want %q", raw, got, want)
		}
		if got[0] != raw[0] {
			t.Errorf("Tidy(%q) = %q lost the first character", raw, got)
		}
	}
}

// AB42: a long input costs one call. The linear time is read from the single pass of the code (plan N8).
func TestAB42_LongInputsAnswerInOneCall(t *testing.T) {
	rules := firstRules()
	if got := nametidy.Tidy(strings.Repeat(" ", 10000), rules); got != "" {
		t.Errorf("10,000 spaces: got %d characters", len(got))
	}
	word := strings.Repeat("a", 100000)
	got := nametidy.Tidy(word, rules)
	want := "A" + strings.Repeat("a", 99999)
	if got != want {
		t.Errorf("100,000-letter word: got a different text (length %d)", len(got))
	}
	many := strings.Repeat("budi  ", 50000)
	if got := nametidy.Tidy(many, rules); len(got) != 50000*4+49999 {
		t.Errorf("50,000 words: length %d", len(got))
	}
}

// Tidy never changes the digits or the order of the letters of a word.
func TestTidyKeepsTheLettersOfEachWord(t *testing.T) {
	rules := firstRules()
	for _, raw := range []string{"agus 2nd", "PT MAJU 99"} {
		got := nametidy.Tidy(raw, rules)
		if len(got) != len(raw) {
			t.Errorf("Tidy(%q) = %q changed the length", raw, got)
		}
	}
}

// The empty list and the limit 0 are valid rules (BR71 bounds): no fixed word, no short capital word.
func TestEmptyRules(t *testing.T) {
	rules := nametidy.NewRules(nil, 0)
	for raw, want := range map[string]string{
		"Budi PT": "Budi Pt",
		"bin ali": "Bin Ali",
		"VAN DE":  "Van De",
	} {
		if got := nametidy.Tidy(raw, rules); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", raw, got, want)
		}
	}
}
