// The adjust form (leave ui.md → Forms, BR15, AC18): days as text with a decimal comma, converted to the wire number.
import { describe, expect, it } from "vitest";
import { adjustFormDefaults, AdjustFormSchema, toAdjustCommand } from "@/features/leave/adjust-form.values";

const REASON = "Koreksi saldo akhir tahun";

const messagesOf = (values: Parameters<typeof AdjustFormSchema.safeParse>[0]) => {
    const result = AdjustFormSchema.safeParse(values);
    return result.success ? [] : result.error.issues.map((issue) => `${issue.path.join(".")}: ${issue.message}`);
};

describe("AdjustFormSchema", () => {
    it("starts with the annual bucket and empty text", () => {
        expect(adjustFormDefaults()).toEqual({ bucket: "ANNUAL", days: "", reason: "" });
    });

    it("accepts steps of half a day, positive or negative, with a comma or a point", () => {
        for (const days of ["1", "0,5", "0.5", "-2", "-1,5", "12"]) {
            expect(messagesOf({ bucket: "ANNUAL", days, reason: REASON })).toEqual([]);
        }
    });

    it("refuses a fraction that only rounds to a half day (tofe-r1-s2-F1)", () => {
        expect(messagesOf({ bucket: "ANNUAL", days: "0,49999999999999999", reason: REASON })).toEqual(["days: Hari harus kelipatan 0,5"]);
        expect(messagesOf({ bucket: "ANNUAL", days: "1.5000000000000001", reason: REASON })).toEqual(["days: Hari harus kelipatan 0,5"]);
    });

    it("accepts a half-day fraction with trailing zeros", () => {
        expect(messagesOf({ bucket: "ANNUAL", days: "0,50", reason: REASON })).toEqual([]);
        expect(toAdjustCommand({ bucket: "ANNUAL", days: "2,500", reason: REASON }).days).toBe(2.5);
    });

    it("refuses 0, a step that is not 0,5, empty text, and non-numbers", () => {
        expect(messagesOf({ bucket: "ANNUAL", days: "0", reason: REASON })).toEqual(["days: Hari tidak boleh 0"]);
        expect(messagesOf({ bucket: "ANNUAL", days: "0,3", reason: REASON })).toEqual(["days: Hari harus kelipatan 0,5"]);
        expect(messagesOf({ bucket: "ANNUAL", days: "", reason: REASON })).toEqual(["days: Hari wajib diisi"]);
        expect(messagesOf({ bucket: "ANNUAL", days: "abc", reason: REASON })).toEqual(["days: Hari harus berupa angka"]);
        expect(messagesOf({ bucket: "ANNUAL", days: "1001", reason: REASON })).toEqual(["days: Hari maksimal 1.000"]);
    });

    it("needs a reason of 10 to 1,000 characters (BR15)", () => {
        expect(messagesOf({ bucket: "ANNUAL", days: "1", reason: "pendek" })).toEqual(["reason: Alasan minimal 10 karakter"]);
        expect(messagesOf({ bucket: "ANNUAL", days: "1", reason: "x".repeat(1001) })).toEqual(["reason: Alasan maksimal 1.000 karakter"]);
        expect(messagesOf({ bucket: "ANNUAL", days: "1", reason: "x".repeat(1000) })).toEqual([]);
    });

    it("refuses a bucket that is not in the contract", () => {
        expect(messagesOf({ bucket: "BONUS" as never, days: "1", reason: REASON })).toEqual(["bucket: Jenis saldo tidak valid"]);
    });
});

describe("toAdjustCommand", () => {
    it("sends `days` as a number and never `units` (AC18)", () => {
        const command = toAdjustCommand({ bucket: "COMPENSATORY", days: "-1,5", reason: `  ${REASON}  ` });
        expect(command).toEqual({ bucket: "COMPENSATORY", days: -1.5, reason: REASON });
        expect(command).not.toHaveProperty("units");
        expect(command).not.toHaveProperty("idempotency_key");
    });
});
