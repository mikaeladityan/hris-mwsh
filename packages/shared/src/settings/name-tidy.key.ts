import table from "./name-tidy.key-table.json" with { type: "json" };

// The match key of a word for the name tidy-up rules (docs/modules/employee/README.md BR72): per rune
// `unicode.ToLower(unicode.ToUpper(r))` of Go. JavaScript has only full case mapping (`İ` lower-cases to two code
// points), so no JavaScript call gives the Go key. The table lists every rune whose Go key differs from itself. It was
// written once by a scratch Go program; a Go test of `platform/nametidy` checks it for every rune in both directions.
// The browser check that uses this key is advisory: the server decides (AC176).

const KEYS: Readonly<Record<string, number>> = table.keys;

/** The key of one rune (a code point). */
export const matchKeyOfRune = (codePoint: number): number => KEYS[String(codePoint)] ?? codePoint;

/** The key of a word: the key of each code point in order. Two words are the same word when their keys are equal. */
export const nameTidyKey = (word: string): string => {
  let key = "";
  for (const char of word) key += String.fromCodePoint(matchKeyOfRune(char.codePointAt(0) ?? 0));
  return key;
};
