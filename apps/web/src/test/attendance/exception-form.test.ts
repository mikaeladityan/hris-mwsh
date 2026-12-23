import { describe, expect, it } from "vitest";
import { ExceptionFormSchema, toExceptionCommand, type ExceptionFormValues } from "@/features/attendance/exception-form.schema";

const ID = "11111111-1111-4111-8111-111111111111";
const base = (overrides: Partial<ExceptionFormValues> = {}): ExceptionFormValues => ({
  employee_id: ID,
  valid_from: "2027-02-01",
  valid_until: "2027-02-05",
  reason: "Tugas luar kota",
  ...overrides,
});
const issues = (values: unknown) => {
  const result = ExceptionFormSchema.safeParse(values);
  return result.success ? [] : result.error.issues.map((issue) => ({ path: issue.path.join("."), message: issue.message }));
};

describe("the form of an exception of Titik Absen (BR11, AC13)", () => {
  it("accepts a valid form", () => {
    expect(ExceptionFormSchema.safeParse(base()).success).toBe(true);
  });

  it("needs an employee, two dates, and a reason of 10 to 1,000 characters", () => {
    expect(issues(base({ employee_id: "" })).map((item) => item.path)).toContain("employee_id");
    expect(issues(base({ valid_from: "" })).map((item) => item.path)).toContain("valid_from");
    expect(issues(base({ reason: "a".repeat(9) }))).toContainEqual({ path: "reason", message: "Alasan minimal 10 karakter" });
    expect(ExceptionFormSchema.safeParse(base({ reason: "a".repeat(10) })).success).toBe(true);
    expect(ExceptionFormSchema.safeParse(base({ reason: "a".repeat(1000) })).success).toBe(true);
    expect(issues(base({ reason: "a".repeat(1001) })).map((item) => item.path)).toContain("reason");
  });

  it("refuses an end date that is not after the start, because the end is exclusive (AC13)", () => {
    expect(issues(base({ valid_until: "2027-02-01" }))).toContainEqual({ path: "valid_until", message: "Tanggal akhir harus setelah tanggal mulai" });
    expect(issues(base({ valid_until: "2027-01-31" })).map((item) => item.path)).toContain("valid_until");
    expect(ExceptionFormSchema.safeParse(base({ valid_until: "2027-02-02" })).success).toBe(true);
  });

  it("builds the command with the one mode of today and no key", () => {
    expect(toExceptionCommand(ExceptionFormSchema.parse(base()))).toEqual({
      employee_id: ID,
      mode: "NO_ZONE_CHECK",
      valid_from: "2027-02-01",
      valid_until: "2027-02-05",
      reason: "Tugas luar kota",
    });
  });
});
