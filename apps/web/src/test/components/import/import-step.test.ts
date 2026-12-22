import { describe, expect, it } from "vitest";
import type { ImportPreviewDTO, ImportRunStatusDTO } from "@/lib/contract-types";
import { deriveImportStep, IMPORT_STEP_NUMBER } from "@/components/import/import-step";
import { csvFileProblem, formatImportLimit, importConfirmText } from "@/components/import/import-messages";

const file = new File(["A\r\n1\r\n"], "data.csv", { type: "text/csv" });

const preview: ImportPreviewDTO = {
  import_id: "11111111-1111-4111-8111-111111111111",
  total_rows: 120,
  valid_rows: 112,
  error_rows: 8,
  warning_rows: 0,
  issues: [],
  issues_total: 0,
  headers: ["NAMA"],
  sample_rows: [],
  expires_at: "2026-12-23T10:00:00Z",
};

const status = (state: ImportRunStatusDTO["state"]): ImportRunStatusDTO => ({
  import_id: preview.import_id,
  state,
  progress: state === "completed" ? 100 : 10,
  total_rows: 120,
  failed_code: null,
  result: null,
});

describe("deriveImportStep (FT05)", () => {
  it("is idle with nothing chosen", () => {
    expect(deriveImportStep({})).toBe("idle");
    expect(deriveImportStep({ file: null, preview: null, importId: null, status: null })).toBe("idle");
  });

  it("is uploading while a file waits for its preview", () => {
    expect(deriveImportStep({ file })).toBe("uploading");
  });

  it("is uploading while the module sends the file, without a File object (q1-F1)", () => {
    expect(deriveImportStep({ isUploading: true })).toBe("uploading");
    expect(deriveImportStep({ isUploading: false })).toBe("idle");
  });

  it("is previewing once the preview exists, even with the file still set", () => {
    expect(deriveImportStep({ file, preview })).toBe("previewing");
  });

  it("is executing after execute answered and before the first status", () => {
    expect(deriveImportStep({ file, preview, importId: preview.import_id })).toBe("executing");
  });

  it.each(["queued", "active"] as const)("is executing for a %s run", (state) => {
    expect(deriveImportStep({ file, preview, importId: preview.import_id, status: status(state) })).toBe("executing");
  });

  it.each(["completed", "failed"] as const)("is done for a %s run", (state) => {
    expect(deriveImportStep({ file, preview, importId: preview.import_id, status: status(state) })).toBe("done");
  });

  it("maps the steps to the four step numbers of ImportSteps", () => {
    expect(IMPORT_STEP_NUMBER).toEqual({ idle: 1, uploading: 1, previewing: 2, executing: 3, done: 4 });
  });
});

describe("importConfirmText (BR21, AC18)", () => {
  it("names the valid and the invalid count", () => {
    expect(importConfirmText(112, 8)).toBe("Impor 112 baris valid? 8 baris tidak valid tidak akan diimpor.");
  });

  it("has no second clause without invalid rows", () => {
    expect(importConfirmText(120, 0)).toBe("Impor 120 baris valid?");
  });

  it("groups thousands with the Indonesian separator", () => {
    expect(importConfirmText(1200, 1000)).toBe("Impor 1.200 baris valid? 1.000 baris tidak valid tidak akan diimpor.");
  });
});

describe("csvFileProblem (AC17, FF05: UX only)", () => {
  const limit = 5 * 1024 * 1024;

  it("accepts a CSV file within the limit", () => {
    expect(csvFileProblem(file, limit)).toBeNull();
    expect(csvFileProblem(new File(["x"], "DATA.CSV"), limit)).toBeNull();
  });

  it("refuses a name that is not .csv", () => {
    expect(csvFileProblem(new File(["x"], "data.xlsx"), limit)).toBe("Berkas harus berformat CSV.");
  });

  it("refuses an empty file", () => {
    expect(csvFileProblem(new File([], "data.csv"), limit)).toBe("Berkas kosong. Pilih berkas yang berisi data.");
  });

  it("refuses a file over the limit and names the limit", () => {
    expect(csvFileProblem(new File(["xx"], "data.csv"), 1)).toBe("Berkas melebihi batas 1 B.");
  });
});

describe("formatImportLimit", () => {
  it("writes bytes, KB, and MB", () => {
    expect(formatImportLimit(512)).toBe("512 B");
    expect(formatImportLimit(2048)).toBe("2 KB");
    expect(formatImportLimit(5 * 1024 * 1024)).toBe("5 MB");
    expect(formatImportLimit(1.5 * 1024 * 1024)).toBe("1,5 MB");
  });
});
