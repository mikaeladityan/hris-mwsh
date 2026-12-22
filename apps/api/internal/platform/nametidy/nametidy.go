// Package nametidy is the shared tidy function of the employee import (BR47): it makes a typed name look like a
// name. It is a pure function with no database and no module import, so the forms can adopt it later.
package nametidy

import (
	"strings"
	"unicode"
)

// lowerWords are the words that stay in lower case (rule 3).
var lowerWords = map[string]bool{"bin": true, "binti": true, "van": true, "de": true, "al": true}

// Tidy returns the tidy form of a name:
//
//  1. Edge spaces go and a run of white space becomes one space.
//  2. A word of all capital letters and at most 3 letters (digits do not count) stays as it is, unless the whole
//     cell has no lower-case letter. Then the next rules apply to it.
//  3. A word with a dot stays as typed.
//  4. The words bin, binti, van, de, and al are lower case.
//  5. Any other word gets a capital first letter and lower-case letters after it. A letter after a hyphen is a
//     capital; a letter after an apostrophe is not.
func Tidy(raw string) string {
	words := strings.Fields(raw)
	if len(words) == 0 {
		return ""
	}
	hasLower := strings.IndexFunc(raw, unicode.IsLower) >= 0
	for i, w := range words {
		words[i] = tidyWord(w, hasLower)
	}
	return strings.Join(words, " ")
}

func tidyWord(w string, cellHasLower bool) string {
	if cellHasLower && isShortCapitals(w) {
		return w
	}
	if strings.Contains(w, ".") {
		return w
	}
	if lowerWords[strings.ToLower(w)] {
		return strings.ToLower(w)
	}
	var b strings.Builder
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
	return b.String()
}

// isShortCapitals reports a word with at least one letter, every letter a capital, and at most 3 letters.
func isShortCapitals(w string) bool {
	letters := 0
	for _, r := range w {
		if !unicode.IsLetter(r) {
			continue
		}
		if !unicode.IsUpper(r) {
			return false
		}
		letters++
	}
	return letters >= 1 && letters <= 3
}
