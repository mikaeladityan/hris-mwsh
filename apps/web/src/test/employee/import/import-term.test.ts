// One term for the work_arrangement field: the column label "Mode Kerja" and every import text about it.
import { describe, expect, it } from "vitest";
import { IMPORT_COLUMN_LABELS, IMPORT_ISSUE_MESSAGES, IMPORT_TALENTA_PARAMS_REASON } from "@/features/employee/import/import.labels";
import { importErrorMessage } from "@/features/employee/import/use.import-form";
import { ApiClientError } from "@/lib/api-error";

describe("work_arrangement term in the employee import: one term for the column and its messages", () => {
    const column = IMPORT_COLUMN_LABELS.work_arrangement;

    it("the WORK_ARRANGEMENT_NOT_FOUND message starts with the column label", () => {
        expect(IMPORT_ISSUE_MESSAGES.WORK_ARRANGEMENT_NOT_FOUND.toLowerCase().startsWith(column.toLowerCase())).toBe(true);
    });

    it("the Talenta parameter reason names the column label", () => {
        expect(IMPORT_TALENTA_PARAMS_REASON.toLowerCase()).toContain(column.toLowerCase());
    });

    it("the IMPORT_PARAMETERS_REQUIRED text names the column label, and no import text says Pola kerja", () => {
        const error = new ApiClientError(400, "x", { code: "IMPORT_PARAMETERS_REQUIRED" });
        expect(importErrorMessage(error).toLowerCase()).toContain(column.toLowerCase());
        const all = [...Object.values(IMPORT_ISSUE_MESSAGES), IMPORT_TALENTA_PARAMS_REASON, importErrorMessage(error)];
        for (const text of all) expect(text.toLowerCase()).not.toContain("pola kerja");
    });
});
