import { describe, expect, it } from "vitest";
import { instantToLocal, localToInstant } from "@/features/attendance/local-time";
import { CorrectionFormSchema, toCorrectionCommand, type CorrectionFormValues } from "@/features/attendance/correction-form.schema";

const BREAK_ID = "22222222-2222-4222-8222-222222222222";

describe("local time to instant (the zone of the record, never the phone zone)", () => {
  it("turns a WIB, WITA, and WIT time into the UTC instant", () => {
    expect(localToInstant("2027-01-05", "09:12", "Asia/Jakarta")).toBe("2027-01-05T02:12:00.000Z");
    expect(localToInstant("2027-01-05", "09:12", "Asia/Makassar")).toBe("2027-01-05T01:12:00.000Z");
    expect(localToInstant("2027-01-05", "09:12", "Asia/Jayapura")).toBe("2027-01-05T00:12:00.000Z");
  });

  it("crosses midnight both ways", () => {
    expect(localToInstant("2027-01-05", "00:30", "Asia/Jakarta")).toBe("2027-01-04T17:30:00.000Z");
    expect(localToInstant("2027-01-05", "23:59", "Asia/Jayapura")).toBe("2027-01-05T14:59:00.000Z");
  });

  it("refuses a time or a date that does not exist", () => {
    for (const time of ["24:00", "9:12", "09:60", "ab:cd", "", "09:12:00"]) {
      expect(localToInstant("2027-01-05", time, "Asia/Jakarta")).toBeNull();
    }
    expect(localToInstant("2027-02-30", "09:12", "Asia/Jakarta")).toBeNull();
    expect(localToInstant("05-01-2027", "09:12", "Asia/Jakarta")).toBeNull();
  });

  it("turns an instant back into the local date and time of the zone", () => {
    expect(instantToLocal("2027-01-05T02:12:00Z", "Asia/Jakarta")).toEqual({ date: "2027-01-05", time: "09:12" });
    expect(instantToLocal("2027-01-04T17:30:00Z", "Asia/Jakarta")).toEqual({ date: "2027-01-05", time: "00:30" });
    expect(instantToLocal(null, "Asia/Jakarta")).toBeNull();
  });
});

const base = (overrides: Partial<CorrectionFormValues> = {}): CorrectionFormValues => ({
  target: "IN",
  break_id: undefined,
  date: "2027-01-05",
  time: "09:12",
  reason: "Lupa absen masuk",
  ...overrides,
});

describe("correction form (BR22, AC25, AC26, AC28)", () => {
  it("accepts a valid form", () => {
    expect(CorrectionFormSchema.safeParse(base()).success).toBe(true);
  });

  it("checks the reason at 9, 10, 1,000 and 1,001 characters (AC26)", () => {
    const reasonResult = (length: number) => CorrectionFormSchema.safeParse(base({ reason: "a".repeat(length) }));
    expect(reasonResult(9).success).toBe(false);
    expect(reasonResult(10).success).toBe(true);
    expect(reasonResult(1000).success).toBe(true);
    expect(reasonResult(1001).success).toBe(false);
  });

  it("says why the reason is refused, in Indonesian", () => {
    const result = CorrectionFormSchema.safeParse(base({ reason: "pendek" }));
    expect(result.success ? [] : result.error.issues.map((issue) => issue.message)).toContain("Alasan minimal 10 karakter");
  });

  it("needs a break for a break target and refuses one for in and out", () => {
    expect(CorrectionFormSchema.safeParse(base({ target: "BREAK_START" })).success).toBe(false);
    expect(CorrectionFormSchema.safeParse(base({ target: "BREAK_START", break_id: BREAK_ID })).success).toBe(true);
    expect(CorrectionFormSchema.safeParse(base({ target: "OUT", break_id: BREAK_ID })).success).toBe(false);
  });

  it("refuses a time that is not HH:mm", () => {
    const result = CorrectionFormSchema.safeParse(base({ time: "9.12" }));
    expect(result.success ? [] : result.error.issues.map((issue) => issue.message)).toContain("Jam harus berformat JJ:MM, misalnya 09:30");
  });

  it("converts the local date and time of the record zone into new_time, and carries the row version (AC54)", () => {
    const parsed = CorrectionFormSchema.parse(base());
    expect(toCorrectionCommand(parsed, { timeZone: "Asia/Jakarta", rowVersion: 3 })).toEqual({
      target: "IN",
      new_time: "2027-01-05T02:12:00.000Z",
      reason: "Lupa absen masuk",
      row_version: 3,
    });
  });

  it("adds break_id for a break target only", () => {
    const parsed = CorrectionFormSchema.parse(base({ target: "BREAK_END", break_id: BREAK_ID }));
    expect(toCorrectionCommand(parsed, { timeZone: "Asia/Jakarta", rowVersion: 3 })).toMatchObject({ target: "BREAK_END", break_id: BREAK_ID });
  });
});
