// What a 422 of the preview means for the form (permohonan ui.md → Forms): a rule about a date shows at the date field;
// `PATTERN_NOT_ALLOWED` of a day change and `DUPLICATE_REQUEST` show in the banner.
import { describe, expect, it } from "vitest";
import { previewProblem } from "@/features/permohonan/permohonan-preview.problem";
import { ApiClientError } from "@/lib/api-error";

const refusal = (code: string, status = 422) => new ApiClientError(status, "Pesan aturan", { code });

describe("previewProblem", () => {
    it("points OVERLAP and the date rules at the date field of the kind", () => {
        expect(previewProblem(refusal("OVERLAP"), "DAY_CHANGE")).toEqual({ field: "work_date", message: "Pesan aturan" });
        expect(previewProblem(refusal("OVERLAP"), "TIME_OFF")).toEqual({ field: "start_date", message: "Pesan aturan" });
        expect(previewProblem(refusal("DEADLINE_PASSED"), "ATTENDANCE")?.field).toBe("work_date");
    });

    it("shows PATTERN_NOT_ALLOWED of a day change in the banner, not at a field (tofe-r1-s29-F4)", () => {
        expect(previewProblem(refusal("PATTERN_NOT_ALLOWED"), "DAY_CHANGE")).toEqual({ field: null, message: "Pesan aturan" });
    });

    it("shows DUPLICATE_REQUEST in the banner and TYPE_NOT_ALLOWED at the type field", () => {
        expect(previewProblem(refusal("DUPLICATE_REQUEST"), "ATTENDANCE")?.field).toBeNull();
        expect(previewProblem(refusal("TYPE_NOT_ALLOWED"), "TIME_OFF")?.field).toBe("leave_type_id");
    });

    it("gives null for an error that is not a rule answer", () => {
        expect(previewProblem(refusal("X", 500), "TIME_OFF")).toBeNull();
        expect(previewProblem(new Error("x"), "TIME_OFF")).toBeNull();
    });
});
