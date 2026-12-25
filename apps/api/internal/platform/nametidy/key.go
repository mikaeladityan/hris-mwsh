package nametidy

import (
	"strings"
	"unicode"
)

// keyRune is the match key of one rune (BR72): `unicode.ToLower(unicode.ToUpper(r))`. The table
// `packages/shared/src/settings/name-tidy.key-table.json` lists every rune whose key differs from itself, so the page
// computes the same key. A test of this package checks that table for every rune.
func keyRune(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }

// Key returns the match key of a word or a name (BR72): its runes mapped one by one with the rune key. Two words are
// the same word, and two names collide, when their keys are equal. It is the only case folding of the tidy-up.
func Key(s string) string { return strings.Map(keyRune, s) }
