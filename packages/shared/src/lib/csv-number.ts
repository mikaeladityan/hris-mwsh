// One number rule for CSV cells (ADR 0024 §6, BR4, BR5, BR8).
// Both "," and "." are the decimal mark. A number has no thousands separator.

export type CsvNumberRefusal = "invalid" | "ambiguous";

export type CsvNumberResult =
  | { ok: true; value: number | undefined }
  | { ok: false; reason: CsvNumberRefusal };

const NUMBER_PATTERN = /^([+-]?)(\d*)(?:([.,])(\d+))?$/;
const PLAIN_NUMBER_PATTERN = /^[+-]?(\d+|\d*[.,]\d+)$/;

/** Read one CSV cell. An empty cell gives `value: undefined`. */
export function parseCsvNumber(text: string): CsvNumberResult {
  const cell = text.trim();
  if (cell === "") return { ok: true, value: undefined };
  if (!PLAIN_NUMBER_PATTERN.test(cell)) return { ok: false, reason: "invalid" };
  const match = NUMBER_PATTERN.exec(cell);
  if (!match) return { ok: false, reason: "invalid" };
  const integerPart = match[2] ?? "";
  const fraction = match[4] ?? "";
  if (fraction.length === 3 && integerPart.length >= 1 && integerPart.length <= 3 && !integerPart.startsWith("0")) {
    return { ok: false, reason: "ambiguous" };
  }
  const value = Number(cell.replace(",", "."));
  if (!Number.isFinite(value)) return { ok: false, reason: "invalid" };
  // A negative zero is a plain zero.
  return { ok: true, value: value === 0 ? 0 : value };
}

/** Indonesian row message for a refused cell. */
export function csvNumberMessage(text: string, reason: CsvNumberRefusal): string {
  const cell = text.trim();
  if (reason === "invalid") {
    return `Angka '${cell}' tidak valid. Pakai koma atau titik untuk desimal, tanpa pemisah ribuan (contoh: 10000 atau 1,5).`;
  }
  const match = NUMBER_PATTERN.exec(cell);
  const sign = match?.[1] === "-" ? "-" : "";
  const integerPart = match?.[2] ?? "";
  const separator = match?.[3] ?? ".";
  const fraction = match?.[4] ?? "";
  const integerReading = `${sign}${integerPart}${fraction}`;
  const trimmedFraction = fraction.replace(/0+$/, "");
  // Three digits would be ambiguous again, so the decimal reading gets one trailing zero.
  const decimalFraction = trimmedFraction.length === 3 ? `${trimmedFraction}0` : trimmedFraction;
  const decimalReading = `${sign}${integerPart}${decimalFraction === "" ? "" : `${separator}${decimalFraction}`}`;
  return `Angka '${cell}' ambigu. Tulis ${integerReading} atau ${decimalReading}.`;
}
