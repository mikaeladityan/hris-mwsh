// Package nametidy is the shared tidy function of the name write paths (BR47, BR72): it makes a typed name look like a
// name. It is a pure function with no database and no module import (A08). It holds no word and no number (BR71): the
// caller passes the rules that it loaded from the Settings parameter `name_tidy.rules`.
package nametidy

import (
	"strings"
	"unicode"
)

// Rules are the tidy rules of one call: the fixed words and the limit of short capital words (BR71).
type Rules struct {
	// fixed maps the match key of a fixed word to its listed spelling.
	fixed map[string]string
	// shortCapitalsMax is the most letters that a word of capital letters may have to stay as typed.
	shortCapitalsMax int
}

// NewRules builds the rules. Of two words with the same match key it keeps the first, so the result is the same on
// every read (AC175). A limit of 0 or less means that no word counts as a short capital word.
func NewRules(words []string, shortCapitalsMax int) Rules {
	fixed := make(map[string]string, len(words))
	for _, w := range words {
		key := Key(w)
		if _, taken := fixed[key]; !taken {
			fixed[key] = w
		}
	}
	return Rules{fixed: fixed, shortCapitalsMax: shortCapitalsMax}
}

// Tidy returns the tidy form of a name (BR72):
//
//  1. Edge white space goes and each run of white space (unicode.IsSpace) becomes one space.
//  2. The cell shows proper case when some word that is not a fixed word has a lower-case letter that stays lower case
//     in step 3(d). A first letter, or a letter after a hyphen, does not count. In a word with a dot, any
//     lower-case letter counts.
//  3. For each word: (a) a word of capital letters with 1 to N letters stays as typed when the cell shows proper
//     case; (b) a word with a dot stays as typed; (c) a fixed word gets its listed spelling; (d) any other word gets a
//     capital first letter and lower-case letters after it; a letter after a hyphen is a capital, and a letter after
//     an apostrophe is lower case.
//
// The function reads each rune a fixed number of times, so the time is linear in the length of the input (AB42).
func Tidy(raw string, rules Rules) string {
	words := strings.Fields(raw)
	if len(words) == 0 {
		return ""
	}
	spelling := make([]string, len(words)) // the listed spelling of a fixed word
	isFixed := make([]bool, len(words))
	properCase := false
	for i, w := range words {
		if s, ok := rules.fixed[Key(w)]; ok {
			spelling[i], isFixed[i] = s, true
			continue
		}
		if !properCase && hasLowerEvidence(w) {
			properCase = true
		}
	}

	var out strings.Builder
	out.Grow(len(raw))
	for i, w := range words {
		if i > 0 {
			out.WriteByte(' ')
		}
		switch {
		case properCase && isShortCapitals(w, rules.shortCapitalsMax):
			out.WriteString(w)
		case strings.Contains(w, "."):
			out.WriteString(w)
		case isFixed[i]:
			out.WriteString(spelling[i])
		default:
			writeProperCase(&out, w)
		}
	}
	return out.String()
}

// hasLowerEvidence reports whether a word has a lower-case letter that stays lower case in step 3(d) (BR72 step 2).
func hasLowerEvidence(w string) bool {
	if strings.Contains(w, ".") {
		return strings.IndexFunc(w, unicode.IsLower) >= 0
	}
	capital := true
	for _, r := range w {
		switch {
		case r == '-':
			capital = true
		case r == '\'' || r == '’':
			capital = false
		case unicode.IsLetter(r) && capital:
			capital = false
		case unicode.IsLetter(r):
			if unicode.IsLower(r) && unicode.ToLower(r) == r {
				return true
			}
		default:
			capital = false
		}
	}
	return false
}

// writeProperCase writes step 3(d) of a word.
func writeProperCase(b *strings.Builder, w string) {
	capital := true // the next letter is a capital: the first letter, and the letter after a hyphen
	for _, r := range w {
		switch {
		case r == '-':
			b.WriteRune(r)
			capital = true
		case r == '\'' || r == '’':
			b.WriteRune(r)
			capital = false
		case unicode.IsLetter(r) && capital:
			b.WriteRune(unicode.ToUpper(r))
			capital = false
		case unicode.IsLetter(r):
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteRune(r)
			capital = false
		}
	}
}

// isShortCapitals reports a word with at least one letter, every letter a capital, and at most max letters.
func isShortCapitals(w string, max int) bool {
	letters := 0
	for _, r := range w {
		if !unicode.IsLetter(r) {
			continue
		}
		if !unicode.IsUpper(r) {
			return false
		}
		letters++
		if letters > max {
			return false
		}
	}
	return letters >= 1
}
