import { describe, expect, it } from "vitest";
import {
    formOptionsTimeZone,
    formOptionsWorkDate,
    PERMOHONAN_FILE_MAX_BYTES,
    PERMOHONAN_FILE_MAX_COUNT,
    PermohonanFormSchema,
    permohonanFormDefaults,
    permohonanFormSchemaFor,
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

describe("the ATTENDANCE form (BR10, AC9): local times become instants in the work zone", () => {
    const WIB = "Asia/Jakarta";
    const attendance = (over: Partial<PermohonanFormValues> = {}): PermohonanFormValues => ({
        ...permohonanFormDefaults(),
        kind: "ATTENDANCE",
        work_date: "2027-01-05",
        attendance_kind: "FORGOT_CLOCK_IN",
        proposed_in: "08:30",
        ...over,
    });

    it("needs the sub-kind and the work date", () => {
        const schema = permohonanFormSchemaFor(WIB);
        const result = schema.safeParse(attendance({ attendance_kind: "", work_date: "" }));
        const paths = result.success ? [] : result.error.issues.map((issue) => issue.path[0]);
        expect(paths).toContain("attendance_kind");
        expect(paths).toContain("work_date");
    });

    it("needs the proposed in for a forgotten clock in, and the proposed out for a forgotten clock out", () => {
        const schema = permohonanFormSchemaFor(WIB);
        expect(schema.safeParse(attendance()).success).toBe(true);
        expect(schema.safeParse(attendance({ proposed_in: "" })).success).toBe(false);
        expect(schema.safeParse(attendance({ attendance_kind: "FORGOT_CLOCK_OUT", proposed_in: "", proposed_out: "17:05" })).success).toBe(true);
        expect(schema.safeParse(attendance({ attendance_kind: "FORGOT_CLOCK_OUT", proposed_in: "", proposed_out: "" })).success).toBe(false);
    });

    it("takes no time for a reason sub-kind and refuses a time of another sub-kind", () => {
        const schema = permohonanFormSchemaFor(WIB);
        expect(schema.safeParse(attendance({ attendance_kind: "LATE_REASON", proposed_in: "", reason: "Macet" })).success).toBe(true);
        expect(schema.safeParse(attendance({ attendance_kind: "FORGOT_CLOCK_IN", proposed_out: "17:00" })).success).toBe(false);
    });

    it("drops the hidden values of the kind that the user left (switch from a time off)", () => {
        const left = attendance({ leave_type_id: TYPE_ID, start_date: "2027-01-11", day_part: "FULL" });
        const values = permohonanFormSchemaFor(WIB).parse(left);
        expect(toPermohonanCreateCommand(values, undefined, WIB)).toEqual({
            kind: "ATTENDANCE",
            work_date: "2027-01-05",
            attendance_kind: "FORGOT_CLOCK_IN",
            proposed_in: "2027-01-05T01:30:00.000Z",
        });
    });

    it("refuses a time that is not JJ:MM", () => {
        const result = permohonanFormSchemaFor(WIB).safeParse(attendance({ proposed_in: "8.30" }));
        expect(result.success ? [] : result.error.issues.map((issue) => issue.path[0])).toContain("proposed_in");
    });

    it("refuses a time when the work zone is unknown", () => {
        const result = permohonanFormSchemaFor(null).safeParse(attendance());
        expect(result.success).toBe(false);
    });

    it("sends the instant of the work zone, never the zone of the phone", () => {
        const values = permohonanFormSchemaFor("Asia/Makassar").parse(attendance({ attendance_kind: "DEVICE_OR_NETWORK_FAILURE", proposed_in: "08:00", proposed_out: "17:00" }));
        const command = toPermohonanCreateCommand(values, undefined, "Asia/Makassar");
        expect(command).toEqual({
            kind: "ATTENDANCE",
            work_date: "2027-01-05",
            attendance_kind: "DEVICE_OR_NETWORK_FAILURE",
            proposed_in: "2027-01-05T00:00:00.000Z",
            proposed_out: "2027-01-05T09:00:00.000Z",
        });
    });

    it("builds the preview body with the instants, and waits while the zone is unknown", () => {
        expect(toPermohonanPreviewBody(attendance(), WIB)).toEqual({
            kind: "ATTENDANCE",
            work_date: "2027-01-05",
            attendance_kind: "FORGOT_CLOCK_IN",
            proposed_in: "2027-01-05T01:30:00.000Z",
        });
        expect(toPermohonanPreviewBody(attendance(), null)).toBeNull();
    });

    it("fills a resubmit from the rejected request in the work zone, with no file", () => {
        const rejected = {
            kind: "ATTENDANCE",
            reason: "Lupa",
            time_off: null,
            day_change: null,
            attendance: { work_date: "2027-01-05", occurrence_no: 1, attendance_kind: "FORGOT_CLOCK_IN", proposed_in: "2027-01-05T01:30:00.000Z", proposed_out: null },
            cancellation: null,
        } as unknown as ResponsePermohonanRequestDTO;
        expect(toPermohonanResubmitValues(rejected, WIB)).toMatchObject({ kind: "ATTENDANCE", work_date: "2027-01-05", attendance_kind: "FORGOT_CLOCK_IN", proposed_in: "08:30", proposed_out: "", reason: "Lupa", files: [] });
    });
});

describe("formOptionsWorkDate (A2: the zone of the work date)", () => {
    it("asks for the zone of the chosen date for an attendance fix with a complete date", () => {
        expect(formOptionsWorkDate("ATTENDANCE", "2027-01-05")).toEqual({ work_date: "2027-01-05" });
        expect(formOptionsWorkDate("ATTENDANCE", " 2027-01-05 ")).toEqual({ work_date: "2027-01-05" });
    });

    it("sends no date for another kind, an empty date, or a half typed date (the zone of today then)", () => {
        expect(formOptionsWorkDate("TIME_OFF", "2027-01-05")).toEqual({});
        expect(formOptionsWorkDate("DAY_CHANGE", "2027-01-05")).toEqual({});
        expect(formOptionsWorkDate("ATTENDANCE", "")).toEqual({});
        expect(formOptionsWorkDate("ATTENDANCE", "2027-1-5")).toEqual({});
    });
});

describe("formOptionsTimeZone", () => {
    it("gives the zone of a settled answer, and null while the answer is a placeholder or missing", () => {
        expect(formOptionsTimeZone({ data: { time_zone: "Asia/Jakarta" }, isPlaceholderData: false })).toBe("Asia/Jakarta");
        expect(formOptionsTimeZone({ data: { time_zone: "Asia/Jakarta" }, isPlaceholderData: true })).toBeNull();
        expect(formOptionsTimeZone({})).toBeNull();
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

    it("fills the form from the rejected request and never copies the files, even when it holds an attachment (tofe-r1-s53-F2)", () => {
        const withFile = {
            ...rejected,
            attachments: [{ id: "55555555-5555-4555-8555-555555555555", name: "surat.pdf", mime: "application/pdf", size_bytes: 1024 }],
        } as unknown as ResponsePermohonanRequestDTO;
        expect(toPermohonanResubmitValues(withFile)).toMatchObject({ kind: "TIME_OFF", files: [] });
        expect(toPermohonanResubmitValues(rejected)).toMatchObject({ kind: "TIME_OFF", leave_type_id: TYPE_ID, start_date: "2027-01-11", end_date: "2027-01-12", day_part: "FULL", reason: "Sakit", files: [] });
    });

    it("returns null for a kind that the form does not create", () => {
        expect(toPermohonanResubmitValues({ ...rejected, kind: "CANCELLATION" } as ResponsePermohonanRequestDTO)).toBeNull();
    });
});
