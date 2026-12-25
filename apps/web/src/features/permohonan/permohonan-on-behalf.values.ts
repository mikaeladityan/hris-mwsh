// The form of HR on behalf of an employee (permohonan ui.md → HR on behalf, BR11). The kind checks and the reason of HR
// come from `@hris/shared` (one source, FF02). This file turns "" into a missing key and adds the employee. No `z.coerce`
// (FF04). The form has no file field: the create goes as JSON. The form options of an employee carry no work zone, so the
// attendance fix offers only the sub-kinds that need no local time.
import { PERMOHONAN_KIND_FIELDS, PermohonanOnBehalfReasonSchema } from "@hris/shared/permohonan/common.schema";
import { RequestPermohonanPreviewOnBehalfSchema, toRequestPermohonanPreview } from "@hris/shared/permohonan/request.schema";
import { z } from "zod";
import type { AttendanceRequestKindDTO, RequestPermohonanPreviewOnBehalfDTO } from "@/lib/contract-types";
import type { PermohonanCreateOnBehalfCommand } from "./use.permohonan";

const TEXT_FIELDS = ["leave_type_id", "start_date", "end_date", "day_part", "work_date", "change_kind", "custom_start", "custom_end", "attendance_kind", "reason"] as const;

/** The sub-kinds of an attendance fix that carry a reason and no proposed time. */
const REASON_ONLY_KINDS: readonly AttendanceRequestKindDTO[] = ["LATE_REASON", "EARLY_LEAVE_REASON", "OUT_OF_ZONE_REVIEW"];
export const onBehalfReasonOnlyKinds = (kinds: readonly AttendanceRequestKindDTO[]): AttendanceRequestKindDTO[] =>
    kinds.filter((kind) => REASON_ONLY_KINDS.includes(kind));

const FormShape = z.object({
    employee_id: z.string(),
    kind: z.enum(["TIME_OFF", "DAY_CHANGE", "ATTENDANCE"], { message: "Jenis permohonan wajib dipilih" }),
    leave_type_id: z.string(),
    start_date: z.string(),
    end_date: z.string(),
    day_part: z.string(),
    work_date: z.string(),
    change_kind: z.string(),
    custom_start: z.string(),
    custom_end: z.string(),
    attendance_kind: z.string(),
    reason: z.string(),
    on_behalf_reason: z.string(),
});

export type OnBehalfFormValues = z.input<typeof FormShape>;

export const onBehalfFormDefaults = (): OnBehalfFormValues => ({
    employee_id: "",
    kind: "TIME_OFF",
    leave_type_id: "",
    start_date: "",
    end_date: "",
    day_part: "",
    work_date: "",
    change_kind: "",
    custom_start: "",
    custom_end: "",
    attendance_kind: "",
    reason: "",
    on_behalf_reason: "",
});

/** The texts of the kind as the shared schema reads them. The form keeps the fields of the other kinds but they never reach the wire. */
function presentTexts(values: OnBehalfFormValues): Record<string, string> {
    const out: Record<string, string> = { kind: values.kind };
    const ofKind: readonly string[] = PERMOHONAN_KIND_FIELDS[values.kind];
    for (const field of TEXT_FIELDS) {
        if (field !== "reason" && !ofKind.includes(field)) continue;
        const text = values[field].trim();
        if (text !== "") out[field] = text;
    }
    return out;
}

const kindFieldsOf = (values: OnBehalfFormValues) => RequestPermohonanPreviewOnBehalfSchema.safeParse({ ...presentTexts(values), employee_id: values.employee_id.trim() });

export const onBehalfFormSchema = FormShape.superRefine((values, ctx) => {
    if (values.employee_id.trim() === "") ctx.addIssue({ code: "custom", path: ["employee_id"], message: "Karyawan wajib dipilih" });
    const reason = PermohonanOnBehalfReasonSchema.safeParse(values.on_behalf_reason);
    if (!reason.success) {
        for (const issue of reason.error.issues) ctx.addIssue({ code: "custom", path: ["on_behalf_reason"], message: issue.message });
    }
    // The employee has its own message above: check the kind fields without it.
    const kind = RequestPermohonanPreviewOnBehalfSchema.safeParse({ ...presentTexts(values), employee_id: values.employee_id.trim() || "00000000-0000-4000-8000-000000000000" });
    if (!kind.success) {
        for (const issue of kind.error.issues) ctx.addIssue({ code: "custom", path: issue.path, message: issue.message });
    }
});

/**
 * The body of the preview, or null while the employee is not chosen or the kind fields are not valid yet (the preview then
 * waits). The server counts the days: the client never does (S10, BR16).
 */
export function toOnBehalfPreviewBody(values: OnBehalfFormValues): RequestPermohonanPreviewOnBehalfDTO | null {
    if (values.employee_id.trim() === "") return null;
    const checked = kindFieldsOf(values);
    if (!checked.success) return null;
    return { employee_id: checked.data.employee_id, ...toRequestPermohonanPreview(checked.data) };
}

/** The create command without its key. The values must have passed `onBehalfFormSchema`. */
export function toOnBehalfCreateCommand(values: z.output<typeof onBehalfFormSchema>): PermohonanCreateOnBehalfCommand {
    const checked = RequestPermohonanPreviewOnBehalfSchema.parse({ ...presentTexts(values), employee_id: values.employee_id.trim() });
    return {
        ...toRequestPermohonanPreview(checked),
        employee_id: checked.employee_id,
        on_behalf_reason: PermohonanOnBehalfReasonSchema.parse(values.on_behalf_reason),
    };
}
