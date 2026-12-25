package hrsettings

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// The stored value is checked by the same schema as the catalog, then read (BR71, BR79; ntbe-r1-s10-F1, s10-F2).
// These cases need no database.

func TestRulesFromValueRefusesWhatTheCatalogSchemaRefuses(t *testing.T) { // BR79
	for name, value := range map[string]string{
		"a word with a space":      `{"fixed_words":["dua kata"],"short_capitals_max_letters":3}`,
		"a word with a no-break":   "{\"fixed_words\":[\"dua\u00a0kata\"],\"short_capitals_max_letters\":3}",
		"the same word twice":      `{"fixed_words":["de","de"],"short_capitals_max_letters":3}`,
		"a word of 31 letters":     `{"fixed_words":["` + strings.Repeat("a", 31) + `"],"short_capitals_max_letters":3}`,
		"an extra property":        `{"fixed_words":[],"short_capitals_max_letters":3,"x":1}`,
		"a text":                   `"bin"`,
		"a missing limit":          `{"fixed_words":["bin"]}`,
		"a missing list":           `{"short_capitals_max_letters":3}`,
		"a limit above 10":         `{"fixed_words":[],"short_capitals_max_letters":11}`,
		"a negative limit":         `{"fixed_words":[],"short_capitals_max_letters":-1}`,
		"a non-integer limit":      `{"fixed_words":[],"short_capitals_max_letters":2.5}`,
		"a limit above 10 as 11.0": `{"fixed_words":[],"short_capitals_max_letters":11.0}`,
	} {
		if _, err := rulesFromValue(json.RawMessage(value)); err == nil {
			t.Errorf("%s (%s): want an error", name, value)
		}
	}
}

// The schema type integer accepts 3.0, so a valid stored value must not fail the read.
func TestRulesFromValueReadsAWholeNumberWrittenWithAFraction(t *testing.T) { // BR71
	for _, value := range []string{
		`{"fixed_words":[],"short_capitals_max_letters":3}`,
		`{"fixed_words":[],"short_capitals_max_letters":3.0}`,
		`{"fixed_words":[],"short_capitals_max_letters":3e0}`,
	} {
		rules, err := rulesFromValue(json.RawMessage(value))
		if err != nil {
			t.Fatalf("%s: %v", value, err)
		}
		// With the limit 3, PT stays in capitals; with the limit 0 it would become Pt.
		if got := nametidy.Tidy("Budi PT", rules); got != "Budi PT" {
			t.Errorf("%s: Tidy = %q, want Budi PT", value, got)
		}
	}
}
