package nametidy_test

import (
	"encoding/json"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
)

// keyTablePath is the table that `@hris/shared` reads for the same match key (plan N3). This test only reads it.
const keyTablePath = "../../../../../packages/shared/src/settings/name-tidy.key-table.json"

// keyExceptions are runes whose key differs from the key of their own case mapping (BR73, AC167). A rune listed here
// is a named exception and must also be named in README BR73. The list is empty while the exhaustive test passes.
var keyExceptions = map[rune]string{}

func isSurrogate(r rune) bool { return r >= 0xD800 && r <= 0xDFFF }

// AC167: for every rune r, the key of r equals the key of ToLower(r) and of ToUpper(r). This makes step 3(d) of BR72
// keep the key of a word, so a second save finds the same fixed word.
func TestAC167_KeyIsStableUnderCaseMapping(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if isSurrogate(r) {
			continue
		}
		key := nametidy.Key(string(r))
		lower := nametidy.Key(string(unicode.ToLower(r)))
		upper := nametidy.Key(string(unicode.ToUpper(r)))
		if key == lower && key == upper {
			continue
		}
		if _, named := keyExceptions[r]; !named {
			t.Errorf("rune U+%04X: key %q, key of ToLower %q, key of ToUpper %q (not a named exception)", r, key, lower, upper)
		}
	}
}

type keyTable struct {
	Keys map[string]rune `json:"keys"`
}

// Plan N3: the Go key equals the table of `@hris/shared` for every rune, and equals the rune itself when the rune is
// not in the table. Drift in either direction fails.
func TestKeyTableEqualsTheGoKeyForEveryRune(t *testing.T) {
	raw, err := os.ReadFile(keyTablePath)
	if err != nil {
		t.Fatalf("read the key table: %v", err)
	}
	var table keyTable
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatalf("parse the key table: %v", err)
	}
	if len(table.Keys) == 0 {
		t.Fatal("the key table is empty")
	}
	seen := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if isSurrogate(r) {
			continue
		}
		want := r
		if v, ok := table.Keys[strconv.Itoa(int(r))]; ok {
			want = v
			seen++
		}
		// Compare the whole key: a key of two runes such as "i\u0307" must not pass for "i" (ntbe-r1-s11-F1).
		if got := nametidy.Key(string(r)); got != string(want) {
			t.Fatalf("rune U+%04X: Go key %q, table %q", r, got, string(want))
		}
	}
	if seen != len(table.Keys) {
		t.Errorf("the table has %d entries, %d match a valid rune (an entry for a surrogate or beyond the range)", len(table.Keys), seen)
	}
}

// BR72: the key of a word is the key of each rune in order. Examples of the plan.
func TestKeyExamples(t *testing.T) {
	for _, tc := range []struct{ a, b string }{
		{"ı", "i"}, {"İ", "i"}, {"ſ", "s"}, {"\u212A", "k"}, {"ς", "σ"}, {"ß", "ß"}, {"ǅ", "ǆ"},
		{"Staff", "sTAFF"},
	} {
		if nametidy.Key(tc.a) != nametidy.Key(tc.b) {
			t.Errorf("Key(%q) = %q, Key(%q) = %q, want equal", tc.a, nametidy.Key(tc.a), tc.b, nametidy.Key(tc.b))
		}
	}
	if nametidy.Key("ß") == nametidy.Key("ss") {
		t.Error("the key is per rune: ß and ss must differ")
	}
}

// alphabet holds the characters that break a case rule: Turkish i, long s, Kelvin sign, final sigma, sharp s,
// title-case digraphs, dots, hyphens, apostrophes, digits, white space of several kinds, and format characters.
var alphabet = []rune{
	'a', 'b', 'i', 'k', 's', 'A', 'B', 'I', 'K', 'S', 'Z', 'z', 'ı', 'İ', 'ſ', '\u212A', 'ς', 'σ', 'Σ', 'ß', 'ǅ', 'ǆ', 'Ǆ',
	'é', 'É', 'ñ', '東', 'ᾳ', 'ᾼ', 'ŉ', 'ΐ', '.', '-', '\'', '’', '1', '9', '=', '+', ' ', ' ', '\t', '\u00A0', '\u2003',
	'\u200B', '\u0301', 'ǰ', 'ﬃ', 'Ⅳ', 'ⅳ', 'ⓐ', 'Ⓐ', '\uFFFD',
}

func randomText(rng *rand.Rand, maxLen int) string {
	var b strings.Builder
	for n := rng.Intn(maxLen + 1); n > 0; n-- {
		if rng.Intn(10) == 0 {
			b.WriteRune(rune(rng.Intn(0x2FFF) + 1)) // any rune of the first planes
			continue
		}
		b.WriteRune(alphabet[rng.Intn(len(alphabet))])
	}
	return b.String()
}

func randomWord(rng *rand.Rand) string {
	for {
		w := randomText(rng, 6)
		if w != "" && len(strings.Fields(w)) == 1 && w == strings.TrimSpace(w) && !strings.ContainsFunc(w, unicode.IsSpace) {
			return w
		}
	}
}

func randomRules(rng *rand.Rand) nametidy.Rules {
	var words []string
	switch rng.Intn(4) {
	case 0: // the empty list
	case 1: // all-capital words
		for n := rng.Intn(6); n > 0; n-- {
			words = append(words, strings.ToUpper(randomWord(rng)))
		}
	default:
		for n := rng.Intn(8); n > 0; n-- {
			words = append(words, randomWord(rng))
		}
	}
	return nametidy.NewRules(words, rng.Intn(11))
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// AC167 (BR73): Tidy(Tidy(x)) equals Tidy(x) for random strings and random rule sets (N 0 to 10, the empty list,
// all-capital words).
func TestAC167_TidyIsIdempotent(t *testing.T) {
	rng := rand.New(rand.NewSource(20261225))
	for i := 0; i < 60000; i++ {
		rules := randomRules(rng)
		x := randomText(rng, 24)
		once := nametidy.Tidy(x, rules)
		if twice := nametidy.Tidy(once, rules); twice != once {
			t.Fatalf("not idempotent: Tidy(%q) = %q, again = %q", x, once, twice)
		}
	}
}

// AC167: the list ["i"] and the runes of the plan give a stable result on a second save.
func TestAC167_ListIWithSpecialRunes(t *testing.T) {
	rules := nametidy.NewRules([]string{"i"}, 3)
	if got := nametidy.Tidy("ı", rules); got != "i" {
		t.Errorf("Tidy(ı) = %q, want i", got)
	}
	for _, in := range []string{"ı", "İ", "ſ", "\u212A", "ς", "ß", "ǅ", "ı İ ſ", "budi ı"} {
		once := nametidy.Tidy(in, rules)
		if twice := nametidy.Tidy(once, rules); twice != once {
			t.Errorf("Tidy(%q) = %q, again = %q", in, once, twice)
		}
	}
}

// Plan N2: Key(Tidy(x, rules)) equals Key(collapse(x)) for every valid rule set, compared directly (never two Tidy
// calls). `rbacadmin.CreatePosition` relies on it (T11). A failure of this test stops the launch.
func TestN2_KeyOfTidyEqualsKeyOfCollapse(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 60000; i++ {
		rules := randomRules(rng)
		x := randomText(rng, 24)
		if got, want := nametidy.Key(nametidy.Tidy(x, rules)), nametidy.Key(collapse(x)); got != want {
			t.Fatalf("N2 fails for %q: Key(Tidy) = %q, Key(collapse) = %q", x, got, want)
		}
	}
	// Fixed cases with a listed spelling of another case.
	rules := nametidy.NewRules([]string{"McDonald", "SE", "ı"}, 3)
	for _, x := range []string{"mcdonald", "BUDI se", "I", "ı İ", "  a   b "} {
		if got, want := nametidy.Key(nametidy.Tidy(x, rules)), nametidy.Key(collapse(x)); got != want {
			t.Errorf("N2 fails for %q: %q vs %q", x, got, want)
		}
	}
}
