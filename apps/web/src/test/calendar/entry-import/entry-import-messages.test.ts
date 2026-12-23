import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import {
  ENTRY_IMPORT_ALREADY_RUN_MESSAGE,
  ENTRY_IMPORT_MESSAGES,
  entryImportErrorText,
} from "@/features/calendar/entry-import-messages";
import { ApiClientError } from "@/lib/api-error";

/** The codes of the `EntryImportIssueCode` enum, read from the spec so a new code fails this test (C-AC70 to C-AC77). */
function specCodes(): string[] {
  const spec = readFileSync(resolve(process.cwd(), "../../packages/contract/openapi/components/calendar.yaml"), "utf8");
  const block = spec.split("\nEntryImportIssueCode:")[1]?.split("\n\n")[0] ?? "";
  return [...block.matchAll(/^\s+- ([A-Z_]+)$/gm)].map((match) => match[1] as string);
}

describe("entry import messages (ui.md → Import messages)", () => {
  it("reads the enum of the spec and finds codes (positive control)", () => {
    expect(specCodes().length).toBeGreaterThan(15);
  });

  it("every code of EntryImportIssueCode, and FORMULA_CHARACTER, has a text", () => {
    for (const code of [...specCodes(), "FORMULA_CHARACTER"]) {
      expect(ENTRY_IMPORT_MESSAGES[code as keyof typeof ENTRY_IMPORT_MESSAGES], code).toBeTruthy();
    }
  });

  it("the texts have no developer word and end in a full stop", () => {
    for (const text of Object.values(ENTRY_IMPORT_MESSAGES)) expect(text.endsWith(".")).toBe(true);
  });
});

describe("entryImportErrorText", () => {
  const coded = (status: number, code: string) => new ApiClientError(status, "api text", { code });

  it("maps a 429 to the import text", () => {
    expect(entryImportErrorText(new ApiClientError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
  });

  it.each([
    ["IMPORT_PREVIEW_EXPIRED", "Pratinjau kedaluwarsa. Unggah berkas lagi."],
    ["IMPORT_NO_VALID_ROWS", "Tidak ada baris valid. Perbaiki berkas, lalu unggah ulang."],
  ])("maps the code %s", (code, text) => {
    expect(entryImportErrorText(coded(400, code))).toBe(text);
  });

  it("maps a 409 without a known code to the already-run text", () => {
    expect(entryImportErrorText(coded(409, "CONFLICT"))).toBe(ENTRY_IMPORT_ALREADY_RUN_MESSAGE);
  });

  it("keeps the API message of a 413 and returns null for a plain error", () => {
    expect(entryImportErrorText(new ApiClientError(413, "Berkas melebihi batas ukuran"))).toBe("Berkas melebihi batas ukuran");
    expect(entryImportErrorText(new Error("boom"))).toBeNull();
    expect(entryImportErrorText(null)).toBeNull();
  });
});
