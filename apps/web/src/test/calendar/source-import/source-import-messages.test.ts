import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import {
  SOURCE_IMPORT_MESSAGES,
  sourceImportConfirmText,
  sourceImportErrorText,
} from "@/features/calendar/source-import-messages";
import { ApiClientError } from "@/lib/api-error";

/** The codes of the `SourceImportIssueCode` enum, read from the spec so a new code fails this test (C-AC87). */
function specCodes(): string[] {
  const spec = readFileSync(resolve(process.cwd(), "../../packages/contract/openapi/components/calendar.yaml"), "utf8");
  const block = spec.split("\nSourceImportIssueCode:")[1]?.split("\n\n")[0] ?? "";
  return [...block.matchAll(/^\s+- ([A-Z_]+)$/gm)].map((match) => match[1] as string);
}

describe("source import messages (ui.md → Source import messages)", () => {
  it("reads the enum of the spec and finds codes (positive control)", () => {
    expect(specCodes().length).toBeGreaterThanOrEqual(7);
  });

  it("every code of SourceImportIssueCode, and FORMULA_CHARACTER, has a text", () => {
    for (const code of [...specCodes(), "FORMULA_CHARACTER"]) {
      expect(SOURCE_IMPORT_MESSAGES[code as keyof typeof SOURCE_IMPORT_MESSAGES], code).toBeTruthy();
    }
  });

  it("the confirm text names the days, the years, and the error count, also when it is 0 (C-AC87)", () => {
    expect(sourceImportConfirmText(24, 2, 0)).toBe("24 hari dari 2 tahun akan disimpan sebagai data sumber. 0 baris galat.");
  });
});

describe("sourceImportErrorText (C-AC87, C-AC88)", () => {
  const coded = (status: number, code: string) => new ApiClientError(status, "api text", { code });

  it.each([
    [409, "SYNC_RUNNING", "Sinkronisasi sedang berjalan. Tunggu sampai selesai."],
    [422, "IMPORT_HAS_ERRORS", "Berkas masih punya baris galat. Perbaiki berkas, lalu unggah ulang."],
    [400, "IMPORT_PREVIEW_EXPIRED", "Pratinjau kedaluwarsa. Unggah berkas lagi."],
  ])("maps %s %s", (status, code, text) => {
    expect(sourceImportErrorText(coded(status, code))).toBe(text);
  });

  it("maps a 429, a 409 without a known code, and a plain error", () => {
    expect(sourceImportErrorText(new ApiClientError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
    expect(sourceImportErrorText(coded(409, "CONFLICT"))).toBe("Impor ini sudah dijalankan.");
    expect(sourceImportErrorText(new Error("boom"))).toBeNull();
  });
});
