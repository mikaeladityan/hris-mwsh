import { describe, expect, it } from "vitest";
import {
  IMPORT_FILE_ERROR_MESSAGES,
  IMPORT_UPLOAD_FAILED_MESSAGE,
  importFileErrorText,
  importUploadErrorMessage,
  type ImportFileErrorCode,
} from "@/components/import/import-error-messages";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { ApiClientError } from "@/lib/api-error";

// The status of each file code is the one the API answers (import-platform api.md §1, `csvimport/errors.go`).
const FILE_CODE_STATUS: ReadonlyArray<readonly [ImportFileErrorCode, number]> = [
  ["IMPORT_FILE_INVALID", 400],
  ["IMPORT_HEADER_INVALID", 400],
  ["IMPORT_FILE_TOO_LARGE", 413],
  ["IMPORT_ROW_LIMIT", 413],
];

describe("importFileErrorText", () => {
  it.each(FILE_CODE_STATUS)("returns the map text of %s", (code, status) => {
    expect(importFileErrorText(new ApiClientError(status, "English server message", { code }))).toBe(IMPORT_FILE_ERROR_MESSAGES[code]);
  });

  it("returns undefined for an unknown code, a missing code, and an Object.prototype key", () => {
    expect(importFileErrorText(new ApiClientError(400, "bad", { code: "SOMETHING_ELSE" }))).toBeUndefined();
    expect(importFileErrorText(new ApiClientError(400, "bad"))).toBeUndefined();
    expect(importFileErrorText(new ApiClientError(400, "bad", { code: "toString" }))).toBeUndefined();
  });
});

describe("importUploadErrorMessage (Data Master import screens)", () => {
  it.each(FILE_CODE_STATUS)("shows the Indonesian text, not the English API message, for %s with status %s", (code, status) => {
    const english = "The file is not a valid CSV file.";
    expect(importUploadErrorMessage(new ApiClientError(status, english, { code }))).toBe(IMPORT_FILE_ERROR_MESSAGES[code]);
  });

  it("429 shows the import rate limit text, also with a file code", () => {
    expect(importUploadErrorMessage(new ApiClientError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
    expect(importUploadErrorMessage(new ApiClientError(429, "Too many", { code: "IMPORT_FILE_INVALID" }))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
  });

  // The body limit of the route (`Ukuran berkas impor melebihi batas`, code PAYLOAD_TOO_LARGE) and the BFF route
  // (`FILE_TOO_LARGE`) answer 413 with their own code. Both mean a file over the size limit.
  it.each(["PAYLOAD_TOO_LARGE", "FILE_TOO_LARGE"])("413 with the code %s shows the too-large text", (code) => {
    expect(importUploadErrorMessage(new ApiClientError(413, "Berkas melebihi batas ukuran", { code }))).toBe(
      IMPORT_FILE_ERROR_MESSAGES.IMPORT_FILE_TOO_LARGE,
    );
  });

  // These answers carry an English message (`httpx/errors.go:113`, `middleware/perm.go:19`, `middleware/guard.go:102`).
  // DS-W09: no foreign API text on the screen.
  it.each([
    [500, "Internal Server Error", "INTERNAL_SERVER_ERROR"],
    [403, "Permission required: settings:import", "FORBIDDEN"],
    [401, "Invalid or expired access token", "UNAUTHORIZED"],
  ])("%s with an English API message shows the generic upload text", (status, message, code) => {
    expect(importUploadErrorMessage(new ApiClientError(status, message, { code }))).toBe(IMPORT_UPLOAD_FAILED_MESSAGE);
  });

  it("shows the generic upload text for an unknown code and for no code", () => {
    expect(importUploadErrorMessage(new ApiClientError(400, "bad", { code: "SOMETHING_ELSE" }))).toBe(IMPORT_UPLOAD_FAILED_MESSAGE);
    expect(importUploadErrorMessage(new ApiClientError(400, "bad"))).toBe(IMPORT_UPLOAD_FAILED_MESSAGE);
  });
});
