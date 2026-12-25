import { expect, test } from "bun:test";
import table from "./name-tidy.key-table.json" with { type: "json" };
import { matchKeyOfRune, nameTidyKey } from "./name-tidy.key.js";

// The expected keys below were printed by the scratch Go program that wrote the table
// (`go run /tmp/nametidy-key/main.go <table>`, go1.27.5, Unicode 17.0.0): unicode.ToLower(unicode.ToUpper(r)).
const GO_KEYS: ReadonlyArray<readonly [string, string]> = [
  ["\u0130", "i"], // İ (U+0130)
  ["\u0131", "i"], // ı (U+0131)
  ["\u017F", "s"], // ſ (U+017F)
  ["\u212A", "k"], // Kelvin sign (U+212A)
  ["\u03C2", "\u03C3"], // ς -> σ
  ["\u00DF", "\u00DF"], // ß stays ß
  ["\u01C5", "\u01C6"], // ǅ -> ǆ
];

test("key: each Go key of the BR72 rune set", () => {
  for (const [rune, expected] of GO_KEYS) expect(nameTidyKey(rune)).toBe(expected);
});

test("key: the pairs that the page and the loader must treat as one word", () => {
  expect(nameTidyKey("\u0130")).toBe(nameTidyKey("i"));
  expect(nameTidyKey("\u0131")).toBe(nameTidyKey("i"));
  expect(nameTidyKey("\u0131")).toBe(nameTidyKey("\u0130"));
  expect(nameTidyKey("\u017F")).toBe(nameTidyKey("S"));
  expect(nameTidyKey("SE")).toBe(nameTidyKey("se"));
});

test("key: a rune that is not in the table is its own key", () => {
  expect(nameTidyKey("123 -'.")).toBe("123 -'.");
  expect(nameTidyKey("\u6771\u4EAC")).toBe("\u6771\u4EAC");
  expect(matchKeyOfRune(0x1f600)).toBe(0x1f600);
});

test("key: every listed rune maps to its listed key and a table value is itself a stable key", () => {
  const keys = table.keys as Record<string, number>;
  const entries = Object.entries(keys);
  expect(entries.length).toBeGreaterThan(1000);
  for (const [codePoint, key] of entries) {
    expect(matchKeyOfRune(Number(codePoint))).toBe(key);
    // A key is a fixed point: applying it twice changes nothing, so the key of a tidy result equals the key of its input.
    expect(matchKeyOfRune(key)).toBe(key);
  }
});

test("key: the table names the Go version that wrote it", () => {
  expect(table.goVersion).toMatch(/^go1\.\d+/);
  expect(table.unicodeVersion).toMatch(/^\d+\.\d+\.\d+$/);
});
