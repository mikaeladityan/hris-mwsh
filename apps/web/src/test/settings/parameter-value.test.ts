import { describe, expect, it } from "vitest";
import {
    allowedScopeLevels,
    buildValueFields,
    emptyValue,
    formatLimits,
    formatParameterValue,
    validateValue,
    valueFromForm,
    valueToForm,
} from "@/features/settings/parameter/parameter-value";

const INTEGER_SCHEMA = { type: "integer", minimum: 1, maximum: 10 };
const OBJECT_SCHEMA = {
    type: "object",
    required: ["rate"],
    properties: {
        rate: { type: "number", title: "Tarif" },
        label: { type: "string" },
        active: { type: "boolean" },
        mode: { enum: ["a", "b"] },
    },
};

describe("buildValueFields (D4)", () => {
    it("builds one integer field for an integer schema, with its limits", () => {
        expect(buildValueFields(INTEGER_SCHEMA)).toEqual([
            { path: "value", label: "Nilai", kind: "integer", required: true, min: 1, max: 10 },
        ]);
    });

    it("builds one field per property of an object schema, by JSON Schema type", () => {
        const fields = buildValueFields(OBJECT_SCHEMA);
        expect(fields.map((field) => [field.path, field.kind, field.required])).toEqual([
            ["value.rate", "number", true],
            ["value.label", "text", false],
            ["value.active", "boolean", false],
            ["value.mode", "enum", false],
        ]);
        expect(fields[0]?.label).toBe("Tarif");
        expect(fields[3]?.options).toEqual([
            { value: "a", label: "a" },
            { value: "b", label: "b" },
        ]);
    });

    it("builds an enum select and a boolean switch for a primitive schema", () => {
        expect(buildValueFields({ enum: ["x", "y"] })[0]?.kind).toBe("enum");
        expect(buildValueFields({ type: "boolean" })[0]?.kind).toBe("boolean");
        expect(buildValueFields({ type: "string" })[0]?.kind).toBe("text");
    });
});

describe("value conversion", () => {
    it("starts empty: text for numbers, false for booleans, an object for an object schema", () => {
        expect(emptyValue(INTEGER_SCHEMA)).toBe("");
        expect(emptyValue({ type: "boolean" })).toBe(false);
        expect(emptyValue(OBJECT_SCHEMA)).toEqual({ rate: "", label: "", active: false, mode: "" });
    });

    it("shows a number of the wire as text, and converts the text back to a number", () => {
        expect(valueToForm(INTEGER_SCHEMA, 7)).toBe("7");
        expect(valueFromForm(INTEGER_SCHEMA, "7")).toBe(7);
        expect(valueFromForm(OBJECT_SCHEMA, { rate: "1.5", label: "", active: true, mode: "a" })).toEqual({
            rate: 1.5,
            active: true,
            mode: "a",
        });
    });
});

describe("validateValue (type and required only)", () => {
    it("reports a blank required field and a non-integer", () => {
        expect(validateValue(INTEGER_SCHEMA, "")).toEqual([{ path: ["value"], message: "Nilai wajib diisi" }]);
        expect(validateValue(INTEGER_SCHEMA, "1.5")).toEqual([{ path: ["value"], message: "Nilai harus bilangan bulat" }]);
        expect(validateValue(INTEGER_SCHEMA, "abc")).toEqual([{ path: ["value"], message: "Nilai harus berupa angka" }]);
    });

    it("leaves the limits to the server: 11 passes the browser check (AC3)", () => {
        expect(validateValue(INTEGER_SCHEMA, "11")).toEqual([]);
    });

    it("reports per property of an object", () => {
        expect(validateValue(OBJECT_SCHEMA, { rate: "", label: "", active: false, mode: "" })).toEqual([
            { path: ["value", "rate"], message: "Tarif wajib diisi" },
        ]);
    });
});

describe("allowedScopeLevels (AC44)", () => {
    const all = ["global", "company", "location", "division", "position", "employee_type", "employee"] as const;

    // An employee belongs to one company, so the level Karyawan is bound to one company (settings/flow.md → Scope write rule; E-AC29).
    it("hides Global, Divisi, Posisi, and Tipe Karyawan without company:access:all; Karyawan stays", () => {
        expect(allowedScopeLevels([...all], false)).toEqual(["company", "location", "employee"]);
    });

    it("keeps every level, Karyawan included, with company:access:all", () => {
        expect(allowedScopeLevels([...all], true)).toEqual(["global", "company", "location", "division", "position", "employee_type", "employee"]);
    });
});

describe("formatLimits (AC1)", () => {
    it("shows a range, one bound, allowed values, or a dash", () => {
        expect(formatLimits({ minimum: 1, maximum: 10 })).toBe("1–10");
        expect(formatLimits({ minimum: 1 })).toBe("≥ 1");
        expect(formatLimits({ maximum: 10 })).toBe("≤ 10");
        expect(formatLimits({ allowed_values: ["a", "b"] })).toBe("a, b");
        expect(formatLimits({})).toBe("—");
    });
});

describe("formatParameterValue", () => {
    it("formats a number with its unit, a boolean, text, and an object", () => {
        expect(formatParameterValue(10, "hari")).toBe("10 hari");
        expect(formatParameterValue(true, null)).toBe("Ya");
        expect(formatParameterValue(false, null)).toBe("Tidak");
        expect(formatParameterValue("abc", null)).toBe("abc");
        expect(formatParameterValue({ a: 1 }, null)).toBe('{"a":1}');
        expect(formatParameterValue(null, null)).toBe("—");
    });
});
