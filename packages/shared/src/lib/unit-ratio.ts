// Exact fraction arithmetic for unit conversion ratios (unit-conversion BR5, D07), shared by the API and the web app.
// A value is a bigint numerator over a positive bigint denominator. No step uses Number arithmetic
// on a value, so a path of many levels never loses precision. Only formatRatio rounds.
// The recipe line unit (recipe BR39) reads one helper for the server value and for the sheet preview (AC98).

export type Ratio = { readonly n: bigint; readonly d: bigint };
// The wire form of a ratio: two digit strings, reduced (recipe api.md → F1 delta).
export type RatioText = { readonly n: string; readonly d: string };

export type UnitRef = { readonly id: number; readonly name: string };
export type ConversionLevelInput = {
  readonly parent_unit: UnitRef;
  readonly parent_quantity: number | string;
  readonly child_unit: UnitRef;
  readonly child_quantity: number | string;
};
// A unit conversion read from the database: the base unit and the level rows in id order.
export type ConversionTreeInput = {
  readonly base_unit: UnitRef;
  readonly levels: readonly ConversionLevelInput[];
};
export type UnitValue = { readonly unit: UnitRef; readonly value: Ratio };
// One unit a line can use, with its ratio to the item unit (item units per one of this unit).
export type UnitOption = { readonly unit_id: number; readonly name: string; readonly ratio: RatioText };

// The API maps this error to a 400 at its edge; the web app shows the message.
export class UnitRatioError extends Error {
  readonly code = "INVALID_UNIT_RATIO";

  constructor(message: string) {
    super(message);
    this.name = "UnitRatioError";
  }
}

const DECIMAL_PLACES = 6;
const SCALE = 10n ** BigInt(DECIMAL_PLACES);
const DECIMAL_PATTERN = /^(-?)(\d+)(?:\.(\d{1,6}))?$/;
const DIGITS_PATTERN = /^\d+$/;

const ONE: Ratio = { n: 1n, d: 1n };

const gcd = (a: bigint, b: bigint): bigint => {
  let x = a < 0n ? -a : a;
  let y = b < 0n ? -b : b;
  while (y !== 0n) [x, y] = [y, x % y];
  return x;
};

const makeRatio = (n: bigint, d: bigint): Ratio => {
  if (d === 0n) throw new UnitRatioError("Pembagi konversi tidak boleh nol");
  const divisor = gcd(n, d);
  const sign = d < 0n ? -1n : 1n;
  return divisor === 0n ? { n: 0n, d: 1n } : { n: (sign * n) / divisor, d: (sign * d) / divisor };
};

const invalidDecimal = (): UnitRatioError => new UnitRatioError("Angka konversi harus punya paling banyak 6 desimal");

// Parse a decimal with at most 6 decimals. A number goes through its shortest decimal text,
// so 0.1 becomes 1/10 exactly. Exponent text such as 1e-7 does not match and is rejected.
export const parseRatio = (value: number | string): Ratio => {
  if (typeof value === "number" && !Number.isFinite(value)) throw invalidDecimal();
  const match = DECIMAL_PATTERN.exec(String(value));
  if (!match) throw invalidDecimal();
  const [, sign, whole = "0", fraction = ""] = match;
  const digits = BigInt(`${whole}${fraction}`);
  return makeRatio(sign === "-" ? -digits : digits, 10n ** BigInt(fraction.length));
};

export const multiplyRatio = (a: Ratio, b: Ratio): Ratio => makeRatio(a.n * b.n, a.d * b.d);

export const divideRatio = (a: Ratio, b: Ratio): Ratio => makeRatio(a.n * b.d, a.d * b.n);

export const compareRatio = (a: Ratio, b: Ratio): -1 | 0 | 1 => {
  const left = a.n * b.d;
  const right = b.n * a.d;
  if (left === right) return 0;
  return left < right ? -1 : 1;
};

// Round half up to 6 decimals (half away from zero for a negative value) and drop trailing zeros.
export const formatRatio = (ratio: Ratio): string => {
  const negative = ratio.n < 0n;
  const magnitude = negative ? -ratio.n : ratio.n;
  const scaled = magnitude * SCALE;
  let rounded = scaled / ratio.d;
  if ((scaled % ratio.d) * 2n >= ratio.d) rounded += 1n;
  if (rounded === 0n) return "0";

  const whole = rounded / SCALE;
  const fraction = (rounded % SCALE).toString().padStart(DECIMAL_PLACES, "0").replace(/0+$/, "");
  return `${negative ? "-" : ""}${whole}${fraction ? `.${fraction}` : ""}`;
};

export const ratioToText = (ratio: Ratio): RatioText => ({ n: ratio.n.toString(), d: ratio.d.toString() });

const ratioFromText = (text: RatioText): Ratio => {
  if (!DIGITS_PATTERN.test(text.n) || !DIGITS_PATTERN.test(text.d)) {
    throw new UnitRatioError("Rasio satuan harus berupa dua angka bulat");
  }
  return makeRatio(BigInt(text.n), BigInt(text.d));
};

// The exact value of a level: one child unit is parent_quantity / child_quantity parent units (BR5).
const levelFactor = (level: ConversionLevelInput): Ratio =>
  divideRatio(parseRatio(level.parent_quantity), parseRatio(level.child_quantity));

// Every unit but the base unit, depth first in row order, with its exact value in the base unit.
export const unitValuesInTreeOrder = (conversion: ConversionTreeInput): UnitValue[] => {
  const childrenOf = new Map<number, ConversionLevelInput[]>();
  for (const level of conversion.levels) {
    const siblings = childrenOf.get(level.parent_unit.id) ?? [];
    siblings.push(level);
    childrenOf.set(level.parent_unit.id, siblings);
  }

  const values: UnitValue[] = [];
  const walk = (parentId: number, parentValue: Ratio): void => {
    for (const level of childrenOf.get(parentId) ?? []) {
      const value = multiplyRatio(parentValue, levelFactor(level));
      values.push({ unit: level.child_unit, value });
      walk(level.child_unit.id, value);
    }
  };
  walk(conversion.base_unit.id, ONE);
  return values;
};

// The units a recipe line can use for one component (BR37, BR43): the item unit first with ratio 1/1,
// then the other units of its conversion in tree order. The item unit is the base unit of its conversion.
// A component without a conversion has the item unit only.
export const unitOptionsFor = (itemUnit: UnitRef, conversion: ConversionTreeInput | null | undefined): UnitOption[] => {
  const options: UnitOption[] = [{ unit_id: itemUnit.id, name: itemUnit.name, ratio: ratioToText(ONE) }];
  if (!conversion) return options;
  if (conversion.base_unit.id !== itemUnit.id) {
    throw new UnitRatioError("Satuan item harus sama dengan satuan dasar konversinya");
  }
  for (const { unit, value } of unitValuesInTreeOrder(conversion)) {
    options.push({ unit_id: unit.id, name: unit.name, ratio: ratioToText(value) });
  }
  return options;
};

// The exact value of a line in the item unit (BR39): quantity × ratio. The caller rounds with formatRatio only for display.
export const quantityInItemUnit = (quantity: number | string, ratio: RatioText): Ratio =>
  multiplyRatio(parseRatio(quantity), ratioFromText(ratio));
