// A dot before groups of exactly three digits ("1.000", "12.345.678") is a thousands separator in
// Indonesian spreadsheets, but `sanitizeNumber` reads it as a decimal (1).
const THOUSANDS_DOT = /^\d{1,3}(?:\.\d{3})+$/;
// The only comma `sanitizeNumber` may drop safely: an English thousands comma ("1,580", "1,580.25").
const THOUSANDS_COMMA = /^\d{1,3}(?:,\d{3})+(?:\.\d+)?$/;

/**
 * True when a numeric cell text has two readings, so an import must reject it instead of
 * guessing: a thousands dot, or a comma that is not a thousands comma (a decimal comma, "12,5").
 */
export function isAmbiguousNumberText(value: unknown): boolean {
  if (typeof value !== "string") return false;
  const text = value.trim();
  if (THOUSANDS_DOT.test(text)) return true;
  return text.includes(",") && !THOUSANDS_COMMA.test(text);
}
