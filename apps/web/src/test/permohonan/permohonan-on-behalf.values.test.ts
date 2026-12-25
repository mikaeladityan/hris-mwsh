// The form of HR on behalf (permohonan ui.md → HR on behalf, BR11, AC11). The shared schema checks the kind fields and the
// reason of HR; the form adds the employee. No file field: the create goes as JSON.
import { describe, expect, it } from "vitest";
import {
    onBehalfFormDefaults,
    onBehalfFormSchema,
    onBehalfReasonOnlyKinds,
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

describe("onBehalfReasonOnlyKinds", () => {
    it("keeps the attendance kinds that need no local time (the work zone of the employee is not in the form options)", () => {
        expect(onBehalfReasonOnlyKinds(["FORGOT_CLOCK_IN", "FORGOT_CLOCK_OUT", "DEVICE_OR_NETWORK_FAILURE", "LATE_REASON", "OUT_OF_ZONE_REVIEW", "EARLY_LEAVE_REASON"])).toEqual([
            "LATE_REASON",
            "OUT_OF_ZONE_REVIEW",
            "EARLY_LEAVE_REASON",
        ]);
        expect(onBehalfReasonOnlyKinds(["FORGOT_CLOCK_IN"])).toEqual([]);
    });
});
