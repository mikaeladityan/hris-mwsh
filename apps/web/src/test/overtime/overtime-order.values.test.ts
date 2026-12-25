// The create panel form of an overtime order (overtime ui.md → Create as a side panel, Forms). The form holds local clock times
// of the work location. The preview and the create call send the same UTC window (one conversion point).
import { describe, expect, it } from "vitest";
import {
    OrderFormSchema,
    compensationLocked,
    orderFormDefaults,
    toOrderCreateCommand,
    toOrderPreviewBody,
    type OrderFormValues,
} from "@/features/overtime/overtime-order.values";

const GUID = "11111111-1111-4111-8111-111111111111";
const base = (patch: Partial<OrderFormValues> = {}): OrderFormValues => ({
    ...orderFormDefaults(),
    employee_id: GUID,
    start_date: "2027-03-08",
    start_time: "18:00",
    end_date: "2027-03-08",
    end_time: "20:00",
    reason: "Menyelesaikan laporan akhir bulan",
    ...patch,
});

describe("OrderFormSchema", () => {
    it("accepts a complete form", () => {
        expect(OrderFormSchema.safeParse(base()).success).toBe(true);
    });

    it("needs an employee, the dates, the times, and a reason of 10 characters", () => {
        const result = OrderFormSchema.safeParse(base({ employee_id: "", start_date: "", end_time: "", reason: "singkat" }));
        expect(result.success).toBe(false);
        const paths = result.success ? [] : result.error.issues.map((issue) => issue.path.join("."));
        expect(paths).toEqual(expect.arrayContaining(["employee_id", "start_date", "end_time", "reason"]));
    });

    it("refuses 30 February and accepts 29 February of a leap year (tofe-r1-s18-F2)", () => {
        const refused = OrderFormSchema.safeParse(base({ start_date: "2027-02-30", end_date: "2027-02-30" }));
        expect(refused.success).toBe(false);
        const paths = refused.success ? [] : refused.error.issues.map((issue) => issue.path.join("."));
        expect(paths).toEqual(expect.arrayContaining(["start_date", "end_date"]));
        expect(OrderFormSchema.safeParse(base({ start_date: "2028-02-29", end_date: "2028-02-29" })).success).toBe(true);
    });

    it("refuses a time that is not JJ:MM", () => {
        const result = OrderFormSchema.safeParse(base({ start_time: "6 sore" }));
        expect(result.success).toBe(false);
    });

    it("refuses an end that is not after the start", () => {
        const result = OrderFormSchema.safeParse(base({ end_time: "18:00" }));
        expect(result.success).toBe(false);
        expect(result.success ? [] : result.error.issues.map((issue) => issue.path.join("."))).toContain("end_time");
    });

    it("accepts an overnight window on the next date", () => {
        expect(OrderFormSchema.safeParse(base({ start_time: "22:00", end_date: "2027-03-09", end_time: "02:00" })).success).toBe(true);
    });
});

describe("toOrderPreviewBody", () => {
    it("waits while a field is missing or the zone is unknown", () => {
        expect(toOrderPreviewBody(base({ employee_id: "" }), "Asia/Jakarta")).toBeNull();
        expect(toOrderPreviewBody(base({ end_time: "" }), "Asia/Jakarta")).toBeNull();
        expect(toOrderPreviewBody(base(), undefined)).toBeNull();
    });

    it("waits when the end is not after the start", () => {
        expect(toOrderPreviewBody(base({ end_time: "17:00" }), "Asia/Jakarta")).toBeNull();
    });

    it("converts the local window of the work location to UTC", () => {
        expect(toOrderPreviewBody(base(), "Asia/Jakarta")).toEqual({
            employee_id: GUID,
            window_start: "2027-03-08T11:00:00.000Z",
            window_end: "2027-03-08T13:00:00.000Z",
        });
        expect(toOrderPreviewBody(base(), "Asia/Makassar")).toEqual({
            employee_id: GUID,
            window_start: "2027-03-08T10:00:00.000Z",
            window_end: "2027-03-08T12:00:00.000Z",
        });
    });
});

describe("toOrderCreateCommand", () => {
    it("sends the same UTC window as the preview, with no work_date and no key", () => {
        const values = base({ compensation: "COMP_LEAVE" });
        const preview = toOrderPreviewBody(values, "Asia/Jakarta");
        const command = toOrderCreateCommand(OrderFormSchema.parse(values), "Asia/Jakarta");
        expect(command).toEqual({ ...preview, reason: "Menyelesaikan laporan akhir bulan", compensation: "COMP_LEAVE" });
        expect("work_date" in command).toBe(false);
        expect("idempotency_key" in command).toBe(false);
    });

    it("sends the window of an overnight order across the date change", () => {
        const values = base({ start_time: "22:00", end_date: "2027-03-09", end_time: "02:00" });
        expect(toOrderCreateCommand(OrderFormSchema.parse(values), "Asia/Jakarta")).toMatchObject({
            window_start: "2027-03-08T15:00:00.000Z",
            window_end: "2027-03-08T19:00:00.000Z",
        });
    });
});

describe("compensationLocked", () => {
    it("fixes the compensation to PAY on a workday, and leaves the choice on a rest day or a holiday (BR1, BR11)", () => {
        expect(compensationLocked("WORKDAY")).toBe(true);
        expect(compensationLocked("WEEKLY_REST")).toBe(false);
        expect(compensationLocked("PUBLIC_HOLIDAY")).toBe(false);
        expect(compensationLocked(undefined)).toBe(false);
    });
});
