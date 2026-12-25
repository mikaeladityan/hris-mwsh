// The form of HR on behalf (permohonan ui.md → HR on behalf, BR11, AC11). The shared schema checks the kind fields and the
// reason of HR; the form adds the employee. No file field: the create goes as JSON.
import { describe, expect, it } from "vitest";
import {
    onBehalfFormDefaults,
    onBehalfFormSchema,
    onBehalfFormSchemaFor,
    toOnBehalfCreateCommand,
    toOnBehalfPreviewBody,
    type OnBehalfFormValues,
} from "@/features/permohonan/permohonan-on-behalf.values";

const EMPLOYEE = "11111111-1111-4111-8111-111111111111";
const TYPE = "22222222-2222-4222-8222-222222222222";
const REASON = "Karyawan sakit dan tidak sempat mengajukan.";

const timeOff = (over: Partial<OnBehalfFormValues> = {}): OnBehalfFormValues => ({
    ...onBehalfFormDefaults(),
    employee_id: EMPLOYEE,
    kind: "TIME_OFF",
    leave_type_id: TYPE,
    start_date: "2027-01-11",
    end_date: "2027-01-12",
    on_behalf_reason: REASON,
    ...over,
});

describe("onBehalfFormSchema", () => {
    it("accepts a complete time off request", () => {
        expect(onBehalfFormSchema.safeParse(timeOff()).success).toBe(true);
    });

    it("requires the employee", () => {
        const result = onBehalfFormSchema.safeParse(timeOff({ employee_id: "" }));
        expect(result.success).toBe(false);
        if (!result.success) expect(result.error.issues.some((issue) => issue.path[0] === "employee_id" && issue.message === "Karyawan wajib dipilih")).toBe(true);
    });

    it("requires a reason of HR of 10 to 1,000 characters", () => {
        for (const text of ["", "pendek", "x".repeat(1001)]) {
            const result = onBehalfFormSchema.safeParse(timeOff({ on_behalf_reason: text }));
            expect(result.success).toBe(false);
            if (!result.success) expect(result.error.issues.some((issue) => issue.path[0] === "on_behalf_reason")).toBe(true);
        }
        expect(onBehalfFormSchema.safeParse(timeOff({ on_behalf_reason: "x".repeat(1000) })).success).toBe(true);
    });

    it("keeps the checks of the kind (a time off needs a type and a start date)", () => {
        const result = onBehalfFormSchema.safeParse(timeOff({ leave_type_id: "", start_date: "" }));
        expect(result.success).toBe(false);
        if (!result.success) {
            const paths = result.error.issues.map((issue) => issue.path[0]);
            expect(paths).toContain("leave_type_id");
            expect(paths).toContain("start_date");
        }
    });
});

describe("toOnBehalfPreviewBody", () => {
    it("is null until the employee is chosen", () => {
        expect(toOnBehalfPreviewBody(timeOff({ employee_id: "" }))).toBeNull();
    });

    it("is null while the kind fields are not valid", () => {
        expect(toOnBehalfPreviewBody(timeOff({ start_date: "" }))).toBeNull();
    });

    it("holds the employee and the fields of the kind, and no reason of HR", () => {
        expect(toOnBehalfPreviewBody(timeOff())).toEqual({
            employee_id: EMPLOYEE,
            kind: "TIME_OFF",
            leave_type_id: TYPE,
            start_date: "2027-01-11",
            end_date: "2027-01-12",
        });
    });

    it("is not blocked by a missing reason of HR (the preview waits for the fields only)", () => {
        expect(toOnBehalfPreviewBody(timeOff({ on_behalf_reason: "" }))).not.toBeNull();
    });
});

describe("attachments of HR (BR13, tofe-r1-s29-F1)", () => {
    const pdf = (bytes = 10, type = "application/pdf") => new File([new Uint8Array(bytes)], "surat.pdf", { type });

    it("accepts one JPEG, one PNG, and one PDF together, one of them exactly 5 MiB, and passes all three on in order (BR13, tofe-r2-r2-s20-F3)", () => {
        const jpeg = new File([new Uint8Array(10)], "foto.jpg", { type: "image/jpeg" });
        const png = new File([new Uint8Array(5 * 1024 * 1024)], "pindai.png", { type: "image/png" });
        const doc = pdf();
        const command = toOnBehalfCreateCommand(onBehalfFormSchema.parse(timeOff({ files: [jpeg, png, doc] })));
        expect(command.files).toEqual([jpeg, png, doc]);
        expect(command.files?.[1]).toBe(png);
    });

    it("accepts up to 3 files of JPG, PNG, or PDF within 5 MB, and carries them in the command", () => {
        const values = timeOff({ files: [pdf(), pdf()] });
        const parsed = onBehalfFormSchema.parse(values);
        expect(toOnBehalfCreateCommand(parsed).files).toHaveLength(2);
        expect(toOnBehalfCreateCommand(onBehalfFormSchema.parse(timeOff()))).not.toHaveProperty("files");
    });

    it("refuses a fourth file, a wrong type, and a file above 5 MB at the files field", () => {
        for (const files of [[pdf(), pdf(), pdf(), pdf()], [pdf(10, "image/gif")], [pdf(5 * 1024 * 1024 + 1)]]) {
            const result = onBehalfFormSchema.safeParse(timeOff({ files }));
            expect(result.success).toBe(false);
            if (!result.success) expect(result.error.issues.some((issue) => issue.path[0] === "files")).toBe(true);
        }
    });

    it("keeps the files out of the preview body", () => {
        expect(toOnBehalfPreviewBody(timeOff({ files: [pdf()] }))).not.toHaveProperty("files");
    });
});

describe("toOnBehalfCreateCommand", () => {
    it("adds the employee and the reason of HR, and no empty key of another kind", () => {
        const parsed = onBehalfFormSchema.parse(timeOff({ work_date: "2027-03-01", reason: "  Sakit  " }));
        expect(toOnBehalfCreateCommand(parsed)).toEqual({
            employee_id: EMPLOYEE,
            on_behalf_reason: REASON,
            kind: "TIME_OFF",
            leave_type_id: TYPE,
            start_date: "2027-01-11",
            end_date: "2027-01-12",
            reason: "Sakit",
        });
    });

    it("builds a day change request", () => {
        const parsed = onBehalfFormSchema.parse({
            ...onBehalfFormDefaults(),
            employee_id: EMPLOYEE,
            kind: "DAY_CHANGE",
            work_date: "2027-02-01",
            change_kind: "DAY_OFF",
            on_behalf_reason: REASON,
        });
        expect(toOnBehalfCreateCommand(parsed)).toEqual({
            employee_id: EMPLOYEE,
            on_behalf_reason: REASON,
            kind: "DAY_CHANGE",
            work_date: "2027-02-01",
            change_kind: "DAY_OFF",
        });
    });
});

describe("attendance fix with proposed times in the zone of the employee (A2)", () => {
    const WIB = "Asia/Jakarta";
    const forgotIn = (over: Partial<OnBehalfFormValues> = {}): OnBehalfFormValues => ({
        ...onBehalfFormDefaults(),
        employee_id: EMPLOYEE,
        kind: "ATTENDANCE",
        work_date: "2027-01-05",
        attendance_kind: "FORGOT_CLOCK_IN",
        proposed_in: "08:30",
        on_behalf_reason: REASON,
        ...over,
    });

    it("turns the local time into an instant of the zone in the preview body and the command", () => {
        expect(toOnBehalfPreviewBody(forgotIn(), WIB)).toMatchObject({ employee_id: EMPLOYEE, kind: "ATTENDANCE", proposed_in: "2027-01-05T01:30:00.000Z" });
        const parsed = onBehalfFormSchemaFor(WIB).parse(forgotIn());
        expect(toOnBehalfCreateCommand(parsed, WIB)).toMatchObject({ kind: "ATTENDANCE", work_date: "2027-01-05", attendance_kind: "FORGOT_CLOCK_IN", proposed_in: "2027-01-05T01:30:00.000Z" });
        expect(toOnBehalfCreateCommand(parsed, WIB)).not.toHaveProperty("proposed_out");
    });

    it("uses the zone it gets: 08:30 in Makassar is 00:30Z in both bodies (tofe-r1-s57-F1)", () => {
        const WITA = "Asia/Makassar";
        expect(toOnBehalfPreviewBody(forgotIn(), WITA)).toMatchObject({ proposed_in: "2027-01-05T00:30:00.000Z" });
        const parsed = onBehalfFormSchemaFor(WITA).parse(forgotIn());
        expect(toOnBehalfCreateCommand(parsed, WITA)).toMatchObject({ proposed_in: "2027-01-05T00:30:00.000Z" });
    });

    it("refuses a typed time while the zone is not known, and waits with the preview", () => {
        const result = onBehalfFormSchemaFor(null).safeParse(forgotIn());
        expect(result.success).toBe(false);
        if (!result.success) expect(result.error.issues.some((issue) => issue.path[0] === "proposed_in" && issue.message === "Zona waktu lokasi kerja belum diketahui")).toBe(true);
        expect(toOnBehalfPreviewBody(forgotIn(), null)).toBeNull();
    });

    it("requires the time of a forgotten clock in, and accepts a reason kind without a time", () => {
        expect(onBehalfFormSchemaFor(WIB).safeParse(forgotIn({ proposed_in: "" })).success).toBe(false);
        expect(onBehalfFormSchemaFor(null).safeParse(forgotIn({ attendance_kind: "LATE_REASON", proposed_in: "", reason: "Macet" })).success).toBe(true);
    });
});
