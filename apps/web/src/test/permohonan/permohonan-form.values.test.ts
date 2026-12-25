import { describe, expect, it } from "vitest";
import {
    PERMOHONAN_FILE_MAX_BYTES,
    PERMOHONAN_FILE_MAX_COUNT,
    PermohonanFormSchema,
    permohonanFormDefaults,
    toPermohonanCreateCommand,
    toPermohonanPreviewBody,
    toPermohonanResubmitValues,
    type PermohonanFormValues,
} from "@/features/permohonan/permohonan-form.values";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const TYPE_ID = "11111111-1111-4111-8111-111111111111";
const PREVIOUS_ID = "22222222-2222-4222-8222-222222222222";

const timeOff = (over: Partial<PermohonanFormValues> = {}): PermohonanFormValues => ({
    ...permohonanFormDefaults(),
    kind: "TIME_OFF",
    leave_type_id: TYPE_ID,
    start_date: "2027-01-11",
    end_date: "2027-01-15",
    ...over,
});
const pdf = (bytes = 10, type = "application/pdf") => new File([new Uint8Array(bytes)], "surat.pdf", { type });

describe("PermohonanFormSchema (form-only, no coerce)", () => {
    it("accepts a time off with a type and a start date", () => {
        expect(PermohonanFormSchema.safeParse(timeOff()).success).toBe(true);
    });

    it("needs the type and the start date of a time off", () => {
        const result = PermohonanFormSchema.safeParse(timeOff({ leave_type_id: "", start_date: "" }));
        expect(result.success).toBe(false);
        const paths = result.success ? [] : result.error.issues.map((issue) => issue.path[0]);
        expect(paths).toContain("leave_type_id");
        expect(paths).toContain("start_date");
    });

    it("refuses an end date before the start date, at the end date field", () => {
        const result = PermohonanFormSchema.safeParse(timeOff({ end_date: "2027-01-10" }));
        expect(result.success).toBe(false);
        expect(result.success ? [] : result.error.issues.map((issue) => issue.path[0])).toContain("end_date");
    });

    it("needs the work date and the change kind of a day change, and hours only for custom hours", () => {
        const base = { ...permohonanFormDefaults(), kind: "DAY_CHANGE" as const, work_date: "2027-01-12", change_kind: "DAY_OFF" as const };
        expect(PermohonanFormSchema.safeParse(base).success).toBe(true);
        expect(PermohonanFormSchema.safeParse({ ...base, change_kind: "CUSTOM_HOURS" }).success).toBe(false);
        expect(PermohonanFormSchema.safeParse({ ...base, change_kind: "CUSTOM_HOURS", custom_start: "09:00", custom_end: "16:00" }).success).toBe(true);
    });

    it("refuses more than 3 files, a file above 5 MiB, and a type outside JPEG, PNG, PDF", () => {
        expect(PERMOHONAN_FILE_MAX_COUNT).toBe(3);
        expect(PERMOHONAN_FILE_MAX_BYTES).toBe(5 * 1024 * 1024);
        expect(PermohonanFormSchema.safeParse(timeOff({ files: [pdf(), pdf(), pdf()] })).success).toBe(true);
        expect(PermohonanFormSchema.safeParse(timeOff({ files: [pdf(), pdf(), pdf(), pdf()] })).success).toBe(false);
        expect(PermohonanFormSchema.safeParse(timeOff({ files: [pdf(PERMOHONAN_FILE_MAX_BYTES + 1)] })).success).toBe(false);
        expect(PermohonanFormSchema.safeParse(timeOff({ files: [pdf(10, "image/gif")] })).success).toBe(false);
    });
});

describe("the wire bodies", () => {
    it("builds the preview body with the fields of the kind only and no empty key", () => {
        const body = toPermohonanPreviewBody(PermohonanFormSchema.parse(timeOff({ end_date: "", reason: "" })));
        expect(body).toEqual({ kind: "TIME_OFF", leave_type_id: TYPE_ID, start_date: "2027-01-11" });
    });

    it("returns null for a form that is not valid yet, so the preview waits", () => {
        expect(toPermohonanPreviewBody(timeOff({ start_date: "" }))).toBeNull();
    });

    it("builds the create command with the files and no key of another kind", () => {
        const file = pdf();
        const command = toPermohonanCreateCommand(PermohonanFormSchema.parse(timeOff({ reason: "Keperluan keluarga", files: [file] })));
        expect(command).toEqual({
            kind: "TIME_OFF",
            leave_type_id: TYPE_ID,
            start_date: "2027-01-11",
            end_date: "2027-01-15",
            reason: "Keperluan keluarga",
            files: [file],
        });
    });

    it("adds `previous_request_id` for a resubmit (BR9)", () => {
        const command = toPermohonanCreateCommand(PermohonanFormSchema.parse(timeOff()), PREVIOUS_ID);
        expect(command.previous_request_id).toBe(PREVIOUS_ID);
    });
});

describe("toPermohonanResubmitValues (AC8)", () => {
    const rejected = {
        kind: "TIME_OFF",
        reason: "Sakit",
        time_off: { leave_type_id: TYPE_ID, type_name: "Cuti Tahunan", deducts: "ANNUAL", start_date: "2027-01-11", end_date: "2027-01-12", day_part: "FULL", units: 4 },
        day_change: null,
        attendance: null,
        cancellation: null,
    } as unknown as ResponsePermohonanRequestDTO;

    it("fills the form from the rejected request and never copies the files", () => {
        expect(toPermohonanResubmitValues(rejected)).toMatchObject({ kind: "TIME_OFF", leave_type_id: TYPE_ID, start_date: "2027-01-11", end_date: "2027-01-12", day_part: "FULL", reason: "Sakit", files: [] });
    });

    it("returns null for a kind that the form does not create", () => {
        expect(toPermohonanResubmitValues({ ...rejected, kind: "CANCELLATION" } as ResponsePermohonanRequestDTO)).toBeNull();
    });
});
