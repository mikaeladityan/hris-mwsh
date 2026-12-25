// The form of the create panel (overtime ui.md → Create as a side panel, Forms). The form holds clock times of the work
// location. This file is the one conversion point: the preview and the create call send the same UTC window (to3-s1-F8).
// The reason bound comes from `@hris/shared` (one source, FF02). No `z.coerce` (FF04).
import { OvertimeCompensationSchema, OvertimeReasonSchema } from "@hris/shared/overtime/common.schema";
import { z } from "zod";
import type { OvertimeDayTypeDTO, RequestOvertimePreviewDTO } from "@/lib/contract-types";
import { localToInstant } from "@/lib/local-time";
import type { OvertimeOrderCreateCommand } from "./use.overtime";

const DATE = /^\d{4}-\d{2}-\d{2}$/;
const TIME = /^([01]\d|2[0-3]):[0-5]\d$/;

const FormShape = z.object({
    employee_id: z.string(),
    start_date: z.string(),
    start_time: z.string(),
    end_date: z.string(),
    end_time: z.string(),
    reason: z.string(),
    compensation: z.string(),
});

export type OrderFormValues = z.input<typeof FormShape>;

export const orderFormDefaults = (): OrderFormValues => ({
    employee_id: "",
    start_date: "",
    start_time: "",
    end_date: "",
    end_time: "",
    reason: "",
    compensation: "PAY",
});

// `Date.parse` rolls 30 February over to 2 March, so the round trip must give the same text back.
const isDate = (value: string): boolean => {
    if (!DATE.test(value)) return false;
    const time = Date.parse(`${value}T00:00:00Z`);
    return !Number.isNaN(time) && new Date(time).toISOString().slice(0, 10) === value;
};

export const OrderFormSchema = FormShape.superRefine((values, ctx) => {
    if (values.employee_id.trim() === "") ctx.addIssue({ code: "custom", path: ["employee_id"], message: "Karyawan wajib dipilih" });
    const dates: Array<["start_date" | "end_date", string]> = [
        ["start_date", values.start_date],
        ["end_date", values.end_date],
    ];
    for (const [name, value] of dates) {
        if (value === "") ctx.addIssue({ code: "custom", path: [name], message: "Tanggal wajib diisi" });
        else if (!isDate(value)) ctx.addIssue({ code: "custom", path: [name], message: "Tanggal tidak valid" });
    }
    const times: Array<["start_time" | "end_time", string]> = [
        ["start_time", values.start_time],
        ["end_time", values.end_time],
    ];
    for (const [name, value] of times) {
        if (value === "") ctx.addIssue({ code: "custom", path: [name], message: "Jam wajib diisi" });
        else if (!TIME.test(value)) ctx.addIssue({ code: "custom", path: [name], message: "Jam harus berformat JJ:MM, misalnya 18:00" });
    }
    const reason = OvertimeReasonSchema.safeParse(values.reason);
    if (!reason.success) for (const issue of reason.error.issues) ctx.addIssue({ code: "custom", path: ["reason"], message: issue.message });
    const compensation = OvertimeCompensationSchema.safeParse(values.compensation);
    if (!compensation.success) ctx.addIssue({ code: "custom", path: ["compensation"], message: "Kompensasi wajib dipilih" });
    // Both ends are clock times of one zone, so the text order is the time order.
    const ready = isDate(values.start_date) && isDate(values.end_date) && TIME.test(values.start_time) && TIME.test(values.end_time);
    if (ready && `${values.end_date}T${values.end_time}` <= `${values.start_date}T${values.start_time}`) {
        ctx.addIssue({ code: "custom", path: ["end_time"], message: "Waktu selesai harus setelah waktu mulai" });
    }
});

export type OrderFormOutput = z.output<typeof OrderFormSchema>;

/** The UTC window of the form values in the zone of the work location, or null when a part is missing or does not exist there. */
function utcWindow(values: OrderFormValues, timeZone: string): { window_start: string; window_end: string } | null {
    const start = localToInstant(values.start_date, values.start_time, timeZone);
    const end = localToInstant(values.end_date, values.end_time, timeZone);
    if (start === null || end === null || Date.parse(end) <= Date.parse(start)) return null;
    return { window_start: start, window_end: end };
}

/**
 * The body of the preview, or null while the employee, the zone, or the window is not ready (the preview then waits). The
 * zone comes from the lookup row of the chosen employee.
 */
export function toOrderPreviewBody(values: OrderFormValues, timeZone: string | undefined): RequestOvertimePreviewDTO | null {
    if (values.employee_id.trim() === "" || !timeZone) return null;
    const window = utcWindow(values, timeZone);
    return window ? { employee_id: values.employee_id.trim(), ...window } : null;
}

/** The create command without its key. The values must have passed `OrderFormSchema`. The server derives `work_date` (AB8). */
export function toOrderCreateCommand(values: OrderFormOutput, timeZone: string): OvertimeOrderCreateCommand {
    const window = utcWindow(values, timeZone);
    if (window === null) throw new Error("Waktu tidak valid");
    return {
        employee_id: values.employee_id.trim(),
        ...window,
        reason: OvertimeReasonSchema.parse(values.reason),
        compensation: OvertimeCompensationSchema.parse(values.compensation),
    };
}

/** A workday order is paid: the field shows `Uang Lembur` and is read only. A rest day and a holiday let the user choose (BR1, BR11). */
export const compensationLocked = (dayType: OvertimeDayTypeDTO | undefined): boolean => dayType === "WORKDAY";
