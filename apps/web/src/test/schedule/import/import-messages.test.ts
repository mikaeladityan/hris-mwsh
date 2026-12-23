import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import {
  ASSIGNMENT_IMPORT_ALREADY_RUN_MESSAGE,
  ASSIGNMENT_IMPORT_MESSAGES,
  assignmentImportConfirmText,
  assignmentImportErrorText,
} from "@/features/schedule/import/import-messages";
import { ApiClientError } from "@/lib/api-error";

/** The codes of the `ScheduleAssignmentImportIssueCode` enum, read from the spec so a new code fails this test. */
function specCodes(): string[] {
  const spec = readFileSync(resolve(process.cwd(), "../../packages/contract/openapi/components/schedule.yaml"), "utf8");
  const block = spec.split("\nScheduleAssignmentImportIssueCode:")[1]?.split("\n\n")[0] ?? "";
  return [...block.matchAll(/^\s+- ([A-Z_]+)$/gm)].map((match) => match[1] as string);
}

describe("assignment import messages (AC88)", () => {
  it("reads the enum of the spec and finds codes (positive control)", () => {
    expect(specCodes().length).toBe(14);
  });

  it("every code of the enum, and FORMULA_CHARACTER, has a text", () => {
    for (const code of [...specCodes(), "FORMULA_CHARACTER"]) {
      expect(ASSIGNMENT_IMPORT_MESSAGES[code as keyof typeof ASSIGNMENT_IMPORT_MESSAGES], code).toBeTruthy();
    }
  });

  it("the texts end in a full stop", () => {
    for (const text of Object.values(ASSIGNMENT_IMPORT_MESSAGES)) expect(text.endsWith(".")).toBe(true);
  });
});

describe("assignmentImportConfirmText", () => {
  it("names both counts, also when the invalid count is 0", () => {
    expect(assignmentImportConfirmText(9, 3)).toContain("9");
    expect(assignmentImportConfirmText(9, 3)).toContain("3");
    expect(assignmentImportConfirmText(9, 0)).toContain("0 baris tidak valid");
  });
});

describe("assignmentImportErrorText", () => {
  const coded = (status: number, code: string) => new ApiClientError(status, "api text", { code });

  it("maps a 429 to the import text", () => {
    expect(assignmentImportErrorText(new ApiClientError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
  });

  it.each([
    ["IMPORT_PREVIEW_EXPIRED", "Pratinjau kedaluwarsa. Unggah berkas lagi."],
    ["IMPORT_NO_VALID_ROWS", "Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang."],
    ["IMPORT_HEADER_INVALID", "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang."],
    ["IMPORT_FILE_TOO_LARGE", "Berkas melebihi batas ukuran. Kecilkan berkas, lalu unggah lagi."],
    ["IMPORT_ROW_LIMIT", "Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi."],
  ])("maps the code %s", (code, text) => {
    expect(assignmentImportErrorText(coded(400, code))).toBe(text);
  });

  it("maps a 409 without a known code to the already-run text", () => {
    expect(assignmentImportErrorText(coded(409, "CONFLICT"))).toBe(ASSIGNMENT_IMPORT_ALREADY_RUN_MESSAGE);
  });

  it("falls back to the API message and returns null for a non-API error", () => {
    expect(assignmentImportErrorText(new ApiClientError(500, "Gangguan"))).toBe("Gangguan");
    expect(assignmentImportErrorText(new Error("x"))).toBeNull();
  });
});
