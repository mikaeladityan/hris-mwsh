import { describe, expect, test } from "bun:test";
import {
  EMPLOYEE_IMPORT_MAX_FILE_BYTES,
  FormEmployeeImportUploadSchema,
  RequestEmployeeImportApproveSchema,
  RequestEmployeeImportRejectSchema,
  RequestEmployeeImportSubmitSchema,
  toRequestEmployeeImportApprove,
  toRequestEmployeeImportReject,
  toRequestEmployeeImportSubmit,
} from "./employee-import.schema.ts";

describe("FormEmployeeImportUploadSchema (AC47 UX side)", () => {
  test("a CSV file within 5 MiB passes", () => {
    expect(FormEmployeeImportUploadSchema.safeParse({ file: { name: "karyawan.CSV", size: 1024 } }).success).toBe(true);
    expect(FormEmployeeImportUploadSchema.safeParse({ file: { name: "a.csv", size: EMPLOYEE_IMPORT_MAX_FILE_BYTES } }).success).toBe(true);
  });

  test("an XLSX file, an empty file, and a file over 5 MiB fail", () => {
    expect(FormEmployeeImportUploadSchema.safeParse({ file: { name: "a.xlsx", size: 10 } }).success).toBe(false);
    expect(FormEmployeeImportUploadSchema.safeParse({ file: { name: "a.csv", size: 0 } }).success).toBe(false);
    expect(FormEmployeeImportUploadSchema.safeParse({ file: { name: "a.csv", size: EMPLOYEE_IMPORT_MAX_FILE_BYTES + 1 } }).success).toBe(false);
  });

  test("the Talenta parameters are optional and bounded", () => {
    const file = { name: "talenta.csv", size: 10 };
    expect(FormEmployeeImportUploadSchema.safeParse({ file, company_code: "MDL", work_arrangement: "WFO" }).success).toBe(true);
    expect(FormEmployeeImportUploadSchema.safeParse({ file, company_code: "X".repeat(21) }).success).toBe(false);
    expect(FormEmployeeImportUploadSchema.safeParse({ file, work_arrangement: "X".repeat(101) }).success).toBe(false);
  });

  test("the work_arrangement messages use the term Mode kerja", () => {
    const file = { name: "talenta.csv", size: 10 };
    const messageOf = (work_arrangement: unknown) => {
      const result = FormEmployeeImportUploadSchema.safeParse({ file, work_arrangement });
      return result.success ? "" : result.error.issues.map((issue) => issue.message).join(" | ");
    };
    expect(messageOf(5)).toContain("Mode kerja");
    expect(messageOf("X".repeat(101))).toContain("Mode kerja");
    expect(messageOf(5).toLowerCase()).not.toContain("pola kerja");
    expect(messageOf("X".repeat(101)).toLowerCase()).not.toContain("pola kerja");
  });

  test("a missing file or a non-file value fails", () => {
    expect(FormEmployeeImportUploadSchema.safeParse({}).success).toBe(false);
    expect(FormEmployeeImportUploadSchema.safeParse({ file: "a.csv" }).success).toBe(false);
  });
});

describe("RequestEmployeeImportSubmitSchema (AC64, AC72)", () => {
  test("the hash and the acknowledgement pass and convert to the wire body", () => {
    const parsed = RequestEmployeeImportSubmitSchema.parse({ content_hash: "abc123", warnings_acknowledged: true });
    expect(toRequestEmployeeImportSubmit(parsed)).toEqual({ content_hash: "abc123", warnings_acknowledged: true });
  });

  test("a missing hash, a long hash, a missing flag, or an unknown key fails", () => {
    expect(RequestEmployeeImportSubmitSchema.safeParse({ warnings_acknowledged: false }).success).toBe(false);
    expect(RequestEmployeeImportSubmitSchema.safeParse({ content_hash: "", warnings_acknowledged: false }).success).toBe(false);
    expect(RequestEmployeeImportSubmitSchema.safeParse({ content_hash: "x".repeat(129), warnings_acknowledged: false }).success).toBe(false);
    expect(RequestEmployeeImportSubmitSchema.safeParse({ content_hash: "abc" }).success).toBe(false);
    expect(RequestEmployeeImportSubmitSchema.safeParse({ content_hash: "abc", warnings_acknowledged: false, extra: 1 }).success).toBe(false);
  });
});

describe("RequestEmployeeImportApproveSchema (AC62, AC65)", () => {
  test("the hash passes and an unknown key fails", () => {
    const parsed = RequestEmployeeImportApproveSchema.parse({ content_hash: "abc123" });
    expect(toRequestEmployeeImportApprove(parsed)).toEqual({ content_hash: "abc123" });
    expect(RequestEmployeeImportApproveSchema.safeParse({ content_hash: "abc", state: "APPROVED" }).success).toBe(false);
    expect(RequestEmployeeImportApproveSchema.safeParse({}).success).toBe(false);
  });
});

describe("RequestEmployeeImportRejectSchema (AC64)", () => {
  test("a reason of 1 to 500 characters passes", () => {
    expect(toRequestEmployeeImportReject(RequestEmployeeImportRejectSchema.parse({ reason: "Data belum lengkap" }))).toEqual({
      reason: "Data belum lengkap",
    });
    expect(RequestEmployeeImportRejectSchema.safeParse({ reason: "x".repeat(500) }).success).toBe(true);
  });

  test("an empty reason, a reason over 500 characters, or a missing reason fails", () => {
    expect(RequestEmployeeImportRejectSchema.safeParse({ reason: "" }).success).toBe(false);
    expect(RequestEmployeeImportRejectSchema.safeParse({ reason: "x".repeat(501) }).success).toBe(false);
    expect(RequestEmployeeImportRejectSchema.safeParse({}).success).toBe(false);
  });
});
