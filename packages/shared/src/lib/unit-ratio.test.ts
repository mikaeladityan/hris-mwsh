import { describe, expect, test } from "bun:test";
import {
  UnitRatioError,
  compareRatio,
  divideRatio,
  formatRatio,
  multiplyRatio,
  parseRatio,
  quantityInItemUnit,
  ratioToText,
  unitOptionsFor,
  unitValuesInTreeOrder,
  type ConversionTreeInput,
} from "./unit-ratio.ts";

const KG = { id: 1, name: "KG" };
const PACK = { id: 2, name: "PACK" };
const LEMBAR = { id: 3, name: "LEMBAR" };
const KTP = { id: 4, name: "PCS KTP" };
const KTL = { id: 5, name: "PCS KTL" };
const KTP_PEL = { id: 6, name: "PCS KTP-PEL" };

// The conversion "Absorb 0.6MM" of README AC86 (base KG).
const absorb: ConversionTreeInput = {
  base_unit: KG,
  levels: [
    { parent_unit: KG, parent_quantity: 5000, child_unit: PACK, child_quantity: 150 },
    { parent_unit: PACK, parent_quantity: 1, child_unit: LEMBAR, child_quantity: 100 },
    { parent_unit: LEMBAR, parent_quantity: 1, child_unit: KTP, child_quantity: 232 },
    { parent_unit: LEMBAR, parent_quantity: 1, child_unit: KTL, child_quantity: 256 },
    { parent_unit: LEMBAR, parent_quantity: 1, child_unit: KTP_PEL, child_quantity: 580 },
  ],
};

describe("parseRatio", () => {
  test("reads a decimal as an exact reduced fraction", () => {
    expect(parseRatio("0.1")).toEqual({ n: 1n, d: 10n });
    expect(parseRatio(0.004)).toEqual({ n: 1n, d: 250n });
    expect(parseRatio("1000")).toEqual({ n: 1000n, d: 1n });
    expect(parseRatio("0.000001")).toEqual({ n: 1n, d: 1_000_000n });
    expect(parseRatio("0")).toEqual({ n: 0n, d: 1n });
  });

  test("refuses 7 decimals, an exponent, a comma, a non finite number, and an empty text with UnitRatioError", () => {
    for (const bad of ["0.0000001", "1e-7", "1,5", "", " 1", "abc", Number.NaN, Number.POSITIVE_INFINITY, 1e-7]) {
      expect(() => parseRatio(bad)).toThrow(UnitRatioError);
    }
    const error = (() => { try { parseRatio("x"); } catch (caught) { return caught; } return null; })();
    expect(error).toBeInstanceOf(Error);
    expect((error as UnitRatioError).code).toBe("INVALID_UNIT_RATIO");
  });
});

describe("ratio arithmetic and formatRatio", () => {
  test("multiply, divide, and compare stay exact", () => {
    expect(multiplyRatio(parseRatio("0.5"), parseRatio("0.4"))).toEqual({ n: 1n, d: 5n });
    expect(divideRatio(parseRatio("5000"), parseRatio("150"))).toEqual({ n: 100n, d: 3n });
    expect(compareRatio(parseRatio("0.1"), parseRatio("0.2"))).toBe(-1);
    expect(compareRatio(parseRatio("0.2"), parseRatio("0.2"))).toBe(0);
    expect(compareRatio(parseRatio("0.3"), parseRatio("0.2"))).toBe(1);
    expect(() => divideRatio(parseRatio("1"), parseRatio("0"))).toThrow(UnitRatioError);
  });

  test("formatRatio rounds half up to 6 decimals and drops trailing zeros", () => {
    expect(formatRatio({ n: 1n, d: 3n })).toBe("0.333333");
    expect(formatRatio({ n: 2n, d: 3n })).toBe("0.666667");
    expect(formatRatio({ n: 1n, d: 2_000_000n })).toBe("0.000001");
    expect(formatRatio({ n: 1n, d: 4_000_000n })).toBe("0");
    expect(formatRatio({ n: 12n, d: 1n })).toBe("12");
    expect(formatRatio({ n: 3n, d: 2n })).toBe("1.5");
    expect(formatRatio({ n: -1n, d: 2_000_000n })).toBe("-0.000001");
  });
});

describe("unitValuesInTreeOrder", () => {
  test("lists every unit but the base unit, depth first in row order, with its exact value in the base unit", () => {
    const values = unitValuesInTreeOrder(absorb);
    expect(values.map((entry) => entry.unit.name)).toEqual(["PACK", "LEMBAR", "PCS KTP", "PCS KTL", "PCS KTP-PEL"]);
    expect(values[0]?.value).toEqual({ n: 100n, d: 3n });
    expect(values[1]?.value).toEqual({ n: 1n, d: 3n });
    // 5000 ÷ 150 ÷ 100 ÷ 232 = 5000 / 3,480,000 = 1 / 696.
    expect(values[2]?.value).toEqual({ n: 1n, d: 696n });
  });

  test("a conversion with no level has no value", () => {
    expect(unitValuesInTreeOrder({ base_unit: KG, levels: [] })).toEqual([]);
  });
});

describe("unitOptionsFor", () => {
  test("AC98: the item unit comes first with ratio 1/1, then the other units in tree order", () => {
    const options = unitOptionsFor(KG, absorb);
    expect(options.map((option) => option.name)).toEqual(["KG", "PACK", "LEMBAR", "PCS KTP", "PCS KTL", "PCS KTP-PEL"]);
    expect(options[0]).toEqual({ unit_id: 1, name: "KG", ratio: { n: "1", d: "1" } });
    expect(options.map((option) => option.unit_id)).toEqual([1, 2, 3, 4, 5, 6]);
  });

  test("the ratio is a reduced fraction of two digit strings", () => {
    const options = unitOptionsFor(KG, absorb);
    // 1 PCS KTP = 5000 / (150 × 100 × 232) KG = 5000 / 3,480,000 KG, reduced to 1 / 696.
    expect(options.find((option) => option.name === "PCS KTP")?.ratio).toEqual({ n: "1", d: "696" });
    expect(options.find((option) => option.name === "PACK")?.ratio).toEqual({ n: "100", d: "3" });
    for (const option of options) {
      expect(option.ratio.n).toMatch(/^[1-9]\d*$/);
      expect(option.ratio.d).toMatch(/^[1-9]\d*$/);
    }
  });

  test("a component without a conversion has one option, its item unit", () => {
    expect(unitOptionsFor({ id: 9, name: "PCS" }, null)).toEqual([{ unit_id: 9, name: "PCS", ratio: { n: "1", d: "1" } }]);
    expect(unitOptionsFor({ id: 9, name: "PCS" }, undefined)).toHaveLength(1);
  });

  test("an item unit that is not the base unit of its conversion is an invariant error", () => {
    expect(() => unitOptionsFor({ id: 99, name: "ML" }, absorb)).toThrow(UnitRatioError);
  });

  test("a level quantity can be a decimal string, as a database decimal prints", () => {
    const tree: ConversionTreeInput = {
      base_unit: KG,
      levels: [{ parent_unit: KG, parent_quantity: "0.5", child_unit: PACK, child_quantity: "0.25" }],
    };
    expect(unitOptionsFor(KG, tree)[1]?.ratio).toEqual({ n: "2", d: "1" });
  });
});

describe("quantityInItemUnit", () => {
  const options = unitOptionsFor(KG, absorb);
  const ktp = options.find((option) => option.name === "PCS KTP")!;

  test("AC89: 1000 PCS KTP is 1.436782 KG from the exact fraction, not 1.437", () => {
    expect(formatRatio(quantityInItemUnit(1000, ktp.ratio))).toBe("1.436782");
    // Rounding the unit value first gives the wrong 1000 × 0.001437.
    expect(formatRatio(multiplyRatio(parseRatio("0.001437"), parseRatio(1000)))).toBe("1.437");
  });

  test("AC86: 1 PCS KTP is 0.001437 KG, 1 PCS KTL is 0.001302 KG, 1 PCS KTP-PEL is 0.000575 KG", () => {
    const value = (name: string) => formatRatio(quantityInItemUnit(1, options.find((option) => option.name === name)!.ratio));
    expect(value("PCS KTP")).toBe("0.001437");
    expect(value("PCS KTL")).toBe("0.001302");
    expect(value("PCS KTP-PEL")).toBe("0.000575");
  });

  test("the item unit keeps the quantity; a string quantity works as a number", () => {
    expect(formatRatio(quantityInItemUnit("0.002", options[0]!.ratio))).toBe("0.002");
    expect(formatRatio(quantityInItemUnit(1.5, options[0]!.ratio))).toBe("1.5");
  });

  test("a very small value rounds to 0 (A-F1-3)", () => {
    expect(formatRatio(quantityInItemUnit("0.000001", ktp.ratio))).toBe("0");
  });

  test("AC93: 2 PCS at 1/500 is 0.004; the flag need for demand 100 and size 30 is 12", () => {
    const perPiece = quantityInItemUnit(2, { n: "1", d: "500" });
    expect(formatRatio(perPiece)).toBe("0.004");
    const need = multiplyRatio(multiplyRatio(perPiece, parseRatio(100)), parseRatio(30));
    expect(formatRatio(need)).toBe("12");
  });

  test("a bad ratio text is refused with UnitRatioError", () => {
    for (const ratio of [{ n: "1", d: "0" }, { n: "-1", d: "2" }, { n: "1.5", d: "2" }, { n: "", d: "2" }]) {
      expect(() => quantityInItemUnit(1, ratio)).toThrow(UnitRatioError);
    }
  });

  test("ratioToText writes the reduced digit strings", () => {
    expect(ratioToText({ n: 1n, d: 696n })).toEqual({ n: "1", d: "696" });
  });
});
