// The adjustment upload of the leave module (leave ui.md → Upload wizard, api.md → adjustment-imports): the file route
// rules, the issue texts, and the service call that sends the file with the one reason (BR16).
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const mocks = vi.hoisted(() => ({ uploadCsv: vi.fn() }));
vi.mock("@/lib/import-upload", () => ({ uploadCsv: mocks.uploadCsv }));
vi.mock("@/features/leave/leave.functions", () => ({}));

import {
    LEAVE_IMPORT_DOWNLOAD_RULE,
    LEAVE_IMPORT_TEMPLATE_PATH,
    LEAVE_IMPORT_UPLOAD_PATH,
    LEAVE_IMPORT_UPLOAD_RULE,
} from "@/features/leave/leave.import.rules";
import { LEAVE_IMPORT_ERROR_MESSAGES, LEAVE_IMPORT_MESSAGES, leaveImportErrorText } from "@/features/leave/leave.import.messages";
import { uploadAdjustmentPreview } from "@/features/leave/leave.service";

describe("file route rules", () => {
    it("names the preview and the template operations of the contract", () => {
        expect(LEAVE_IMPORT_UPLOAD_RULE.apiPath).toBe("/api/app/leave/adjustment-imports/preview");
        expect(LEAVE_IMPORT_DOWNLOAD_RULE.apiPath).toBe("/api/app/leave/adjustment-imports/template");
        expect(LEAVE_IMPORT_UPLOAD_PATH).toBe("/api/files/leave-adjustment-import");
        expect(LEAVE_IMPORT_TEMPLATE_PATH).toBe("/api/files/leave-adjustment-import-template");
    });

    it("lets the one text field `reason` travel with the file and no other", () => {
        expect(LEAVE_IMPORT_UPLOAD_RULE.fields).toEqual(["reason"]);
    });

    it("limits the body to 5 MiB of file plus the multipart envelope (BR17)", () => {
        expect(LEAVE_IMPORT_UPLOAD_RULE.maxFileBytes).toBe(5 * 1024 * 1024);
        expect(LEAVE_IMPORT_UPLOAD_RULE.bodyLimitBytes).toBeGreaterThan(LEAVE_IMPORT_UPLOAD_RULE.maxFileBytes);
    });
});

describe("issue texts", () => {
    it("has one Indonesian text for each issue code of the contract", () => {
        const spec = readFileSync(resolve(__dirname, "../../../../../packages/contract/openapi/components/leave.yaml"), "utf8");
        const block = /LeaveAdjustmentIssueCode:\n  type: string\n  enum:\n((?:    - \w+\n)+)/.exec(spec);
        expect(block).not.toBeNull();
        const codes = (block?.[1] ?? "").split("\n").map((line) => line.replace("    - ", "").trim()).filter(Boolean);
        expect(codes.length).toBeGreaterThan(0);
        const messages: Readonly<Record<string, string>> = LEAVE_IMPORT_MESSAGES;
        for (const code of codes) expect(messages[code], code).toBeTruthy();
        expect(LEAVE_IMPORT_MESSAGES.FORMULA_CHARACTER).toBeTruthy();
    });

    it("says the same for an unknown number and for a number out of scope (S05)", () => {
        expect(LEAVE_IMPORT_MESSAGES.EMPLOYEE_NOT_FOUND).toBe("Nomor karyawan tidak ditemukan");
    });

    it("maps the upload error codes and the 429 status", () => {
        expect(LEAVE_IMPORT_ERROR_MESSAGES.IMPORT_FILE_TOO_LARGE).toBe("Berkas melebihi 5 MiB");
        expect(leaveImportErrorText(new ApiClientError(400, "x", { code: "IMPORT_FILE_INVALID" }))).toBe("Berkas tidak dapat dibaca");
        expect(leaveImportErrorText(new ApiClientError(429, "Too many"))).toMatch(/Terlalu banyak/);
        expect(leaveImportErrorText(new ApiClientError(409, "x"))).toBe("Penyesuaian ini sudah dijalankan.");
        expect(leaveImportErrorText(new ApiClientError(422, "Alasan minimal 10 karakter"))).toBe("Alasan minimal 10 karakter");
        expect(leaveImportErrorText(new Error("boom"))).toBeNull();
    });
});

describe("uploadAdjustmentPreview", () => {
    beforeEach(() => mocks.uploadCsv.mockReset());

    it("posts the file and the reason to the app route", async () => {
        const file = new File(["nomor,hari"], "penyesuaian.csv", { type: "text/csv" });
        mocks.uploadCsv.mockResolvedValue({ import_id: "1" });
        await expect(uploadAdjustmentPreview(file, "Saldo awal tahun 2027")).resolves.toEqual({ import_id: "1" });
        expect(mocks.uploadCsv.mock.calls).toEqual([["/api/files/leave-adjustment-import", file, { reason: "Saldo awal tahun 2027" }]]);
    });
});
