import { describe, expect, it } from "vitest";
import { IMPORT_ISSUE_FALLBACK_MESSAGE } from "@/components/import/import-messages";
import { IMPORT_ISSUE_MESSAGES } from "@/features/settings/master-data/import/import.labels";

// The row issue codes of the Data Master import (apps/api/internal/modules/settings/import_preview.go). Each needs its
// own Indonesian text, so the review table shows the cause and not the fallback text (AC71, DS-W09).
const SETTINGS_ISSUE_CODES = [
  "REQUIRED",
  "INVALID_CODE",
  "TOO_LONG",
  "INVALID_TIME_ZONE",
  "INVALID_SORT_ORDER",
  "REFERENCE_NOT_FOUND",
  "DUPLICATE_KEY",
  "NOT_PERMITTED",
] as const;

describe("settings import issue messages", () => {
  it.each(SETTINGS_ISSUE_CODES)("has its own text for %s", (code) => {
    const text = IMPORT_ISSUE_MESSAGES[code];

    expect(text).toBeTruthy();
    expect(text).not.toBe(IMPORT_ISSUE_FALLBACK_MESSAGE);
  });

  it("shows the text of the manual location form for a time zone that is not known (AC71, Mars/Base)", () => {
    expect(IMPORT_ISSUE_MESSAGES.INVALID_TIME_ZONE).toBe("Zona waktu tidak dikenal");
  });

  it("names the first row of a duplicate key and the limits of a too long or a bad order cell", () => {
    expect(IMPORT_ISSUE_MESSAGES.DUPLICATE_KEY).toContain("{first_row}");
    expect(IMPORT_ISSUE_MESSAGES.TOO_LONG).toContain("{max}");
    expect(IMPORT_ISSUE_MESSAGES.INVALID_SORT_ORDER).toContain("{max}");
  });
});
