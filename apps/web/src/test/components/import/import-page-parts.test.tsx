/** @vitest-environment jsdom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ImportModeChoice } from "@/components/import/import-mode-choice";
import {
  COMMON_IMPORT_ISSUE_MESSAGES,
  IMPORT_EXECUTE_CONFLICT_MESSAGE,
  IMPORT_FILE_ERROR_MESSAGES,
  IMPORT_PREVIEW_EXPIRED_MESSAGE,
  importExecuteErrorMessage,
  importUploadErrorMessage,
} from "@/components/import/import-error-messages";
import { ImportReviewSummary } from "@/components/import/import-review-summary";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { ApiClientError } from "@/lib/api-error";

afterEach(cleanup);

describe("importExecuteErrorMessage (ui.md → States)", () => {
  it("409 says the run was started before", () => {
    expect(importExecuteErrorMessage(new ApiClientError(409, "Conflict", { code: "CONFLICT" }))).toBe(IMPORT_EXECUTE_CONFLICT_MESSAGE);
  });

  it("400 IMPORT_PREVIEW_EXPIRED asks for a new upload", () => {
    const error = new ApiClientError(400, "expired", { code: "IMPORT_PREVIEW_EXPIRED" });
    expect(importExecuteErrorMessage(error)).toBe(IMPORT_PREVIEW_EXPIRED_MESSAGE);
  });

  it("429 shows the import rate limit text, not the English limiter text", () => {
    expect(importExecuteErrorMessage(new ApiClientError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
  });

  it("404 says the session of the import is gone", () => {
    expect(importExecuteErrorMessage(new ApiClientError(404, "not found"))).toContain("Unggah berkas lagi");
  });

  it("another status keeps the server message", () => {
    expect(importExecuteErrorMessage(new ApiClientError(500, "Terjadi gangguan"))).toBe("Terjadi gangguan");
  });
});

describe("importUploadErrorMessage", () => {
  it("429 shows the import rate limit text", () => {
    expect(importUploadErrorMessage(new ApiClientError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
  });

  it.each([400, 413])("%s without a file code keeps the server message", (status) => {
    expect(importUploadErrorMessage(new ApiClientError(status, "Berkas melebihi batas ukuran"))).toBe("Berkas melebihi batas ukuran");
  });

  it.each(Object.entries(IMPORT_FILE_ERROR_MESSAGES))("shows the Indonesian text, not the English server message, for %s", (code, text) => {
    expect(importUploadErrorMessage(new ApiClientError(400, "English server message", { code }))).toBe(text);
  });

  it("keeps the server message for an unknown code", () => {
    expect(importUploadErrorMessage(new ApiClientError(400, "bad", { code: "SOMETHING_ELSE" }))).toBe("bad");
  });

  it("429 wins over a file code", () => {
    expect(importUploadErrorMessage(new ApiClientError(429, "Too many", { code: "IMPORT_FILE_INVALID" }))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
  });
});

// BR61, AC141: one fixed Indonesian text per file code of the platform. The API message of these codes is English.
describe("IMPORT_FILE_ERROR_MESSAGES (AC141)", () => {
  it("has a text for exactly the four file codes", () => {
    expect(Object.keys(IMPORT_FILE_ERROR_MESSAGES).sort()).toEqual([
      "IMPORT_FILE_INVALID",
      "IMPORT_FILE_TOO_LARGE",
      "IMPORT_HEADER_INVALID",
      "IMPORT_ROW_LIMIT",
    ]);
  });

  it("keeps the texts that schedule and calendar use, and names the columns and the cell length in the too-large text", () => {
    expect(IMPORT_FILE_ERROR_MESSAGES.IMPORT_FILE_INVALID).toBe("Berkas tidak dapat dibaca sebagai CSV. Simpan ulang sebagai CSV, lalu unggah lagi.");
    expect(IMPORT_FILE_ERROR_MESSAGES.IMPORT_HEADER_INVALID).toBe("Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang.");
    expect(IMPORT_FILE_ERROR_MESSAGES.IMPORT_ROW_LIMIT).toBe("Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi.");
    expect(IMPORT_FILE_ERROR_MESSAGES.IMPORT_FILE_TOO_LARGE).toContain("100 kolom");
    expect(IMPORT_FILE_ERROR_MESSAGES.IMPORT_FILE_TOO_LARGE).toContain("4.096");
  });

});

describe("COMMON_IMPORT_ISSUE_MESSAGES", () => {
  it("has a text for the codes of the platform and of an existing key", () => {
    expect(Object.keys(COMMON_IMPORT_ISSUE_MESSAGES).sort()).toEqual(["FORMULA_CHARACTER", "KEY_EXISTS"]);
  });
});

describe("ImportReviewSummary (AC73)", () => {
  it("shows the warning count and, in mode update, created, updated, and skipped", () => {
    render(<ImportReviewSummary warningRows={3} actions={{ create: 90, update: 15, skip: 7 }} mode="update" />);
    expect(screen.getByText("Peringatan: 3")).toBeTruthy();
    expect(screen.getByText("Baris valid: 90 dibuat, 15 diperbarui, 7 dilewati")).toBeTruthy();
  });

  it("in mode skip counts the rows of existing keys as skipped", () => {
    render(<ImportReviewSummary warningRows={0} actions={{ create: 90, update: 15, skip: 7 }} mode="skip" />);
    expect(screen.queryByText(/Peringatan/)).toBeNull();
    expect(screen.getByText("Baris valid: 90 dibuat, 22 dilewati")).toBeTruthy();
  });

  it("an import without update counts shows created and skipped", () => {
    render(<ImportReviewSummary warningRows={1} actions={{ create: 4, skip: 2 }} mode="skip" />);
    expect(screen.getByText("Baris valid: 4 dibuat, 2 dilewati")).toBeTruthy();
  });
});

describe("ImportModeChoice (BR45)", () => {
  it("offers the two modes, skip checked by default, and reports a change", () => {
    const onChange = vi.fn();
    render(<ImportModeChoice value="skip" onChange={onChange} />);
    const skip = screen.getByRole("radio", { name: "Lewati data yang sudah ada" });
    const update = screen.getByRole("radio", { name: "Perbarui data yang sudah ada" });
    expect(skip.getAttribute("aria-checked")).toBe("true");
    expect(update.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(update);
    expect(onChange).toHaveBeenCalledWith("update");
  });
});
