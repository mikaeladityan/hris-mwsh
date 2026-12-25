// The form of HR on behalf of an employee (permohonan ui.md → HR on behalf, BR11). The kind checks and the reason of HR
// come from `@hris/shared` (one source, FF02). This file turns "" into a missing key and adds the employee. No `z.coerce`
// (FF04). The form holds the attachments like the own form (BR13): with a file the create goes as multipart, without as JSON. The form options of the employee carry the work zone on the
// work date (amendment A2), so the attendance fix offers every sub-kind and turns local times into instants of that zone.
import { PERMOHONAN_KIND_FIELDS, PermohonanKindSchema, PermohonanOnBehalfReasonSchema } from "@hris/shared/permohonan/common.schema";
import { RequestPermohonanPreviewOnBehalfSchema, toRequestPermohonanPreview } from "@hris/shared/permohonan/request.schema";
import { z } from "zod";
import type { RequestPermohonanPreviewOnBehalfDTO } from "@/lib/contract-types";
import { PermohonanFileSchema, attendanceTimesValid, attendanceTimeTexts, refineAttachmentFiles, refineAttendanceTimes } from "./permohonan-form.values";
import type { PermohonanCreateOnBehalfCommand } from "./use.permohonan";

const TEXT_FIELDS = ["leave_type_id", "start_date", "end_date", "day_part", "work_date", "change_kind", "custom_start", "custom_end", "attendance_kind", "reason"] as const;

const FormShape = z.object({
    employee_id: z.string(),
    // The kinds come from the shared schema (FF02): a change of the kinds there reaches the form type.
    kind: PermohonanKindSchema,
    leave_type_id: z.string(),
    start_date: z.string(),
    end_date: z.string(),
    day_part: z.string(),
    work_date: z.string(),
    change_kind: z.string(),
    custom_start: z.string(),
    custom_end: z.string(),
    attendance_kind: z.string(),
    proposed_in: z.string(),
    proposed_out: z.string(),
    reason: z.string(),
    on_behalf_reason: z.string(),
    files: z.array(PermohonanFileSchema),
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
    proposed_in: "",
    proposed_out: "",
    reason: "",
    on_behalf_reason: "",
    files: [],
});

/**
 * The texts of the kind as the shared schema reads them. The form keeps the fields of the other kinds but they never reach
 * the wire. The proposed times of an attendance fix turn into instants of the zone of the employee on the work date.
 */
function presentTexts(values: OnBehalfFormValues, timeZone: string | null): Record<string, string> {
    const out: Record<string, string> = { kind: values.kind };
    const ofKind: readonly string[] = PERMOHONAN_KIND_FIELDS[values.kind];
    for (const field of TEXT_FIELDS) {
        if (field !== "reason" && !ofKind.includes(field)) continue;
        const text = values[field].trim();
        if (text !== "") out[field] = text;
    }
    if (values.kind === "ATTENDANCE" && timeZone !== null) Object.assign(out, attendanceTimeTexts(values, timeZone));
    return out;
}

const kindFieldsOf = (values: OnBehalfFormValues, timeZone: string | null) =>
    RequestPermohonanPreviewOnBehalfSchema.safeParse({ ...presentTexts(values, timeZone), employee_id: values.employee_id.trim() });

/** The form schema for the zone of the employee on the work date. `null` is a zone that is not known yet: it refuses a typed time. */
export const onBehalfFormSchemaFor = (timeZone: string | null) =>
    FormShape.superRefine((values, ctx) => {
        if (values.employee_id.trim() === "") ctx.addIssue({ code: "custom", path: ["employee_id"], message: "Karyawan wajib dipilih" });
        const reason = PermohonanOnBehalfReasonSchema.safeParse(values.on_behalf_reason);
        if (!reason.success) {
            for (const issue of reason.error.issues) ctx.addIssue({ code: "custom", path: ["on_behalf_reason"], message: issue.message });
        }
        // The employee has its own message above: check the kind fields without it.
        const kind = RequestPermohonanPreviewOnBehalfSchema.safeParse({
            ...presentTexts(values, timeZone),
            employee_id: values.employee_id.trim() || "00000000-0000-4000-8000-000000000000",
        });
        if (!kind.success) {
            for (const issue of kind.error.issues) ctx.addIssue({ code: "custom", path: issue.path, message: issue.message });
        }
        if (values.kind === "ATTENDANCE") refineAttendanceTimes(values, timeZone, ctx);
        refineAttachmentFiles(values.files, ctx);
    });
export const onBehalfFormSchema = onBehalfFormSchemaFor(null);

/**
 * The body of the preview, or null while the employee is not chosen or the kind fields are not valid yet (the preview then
 * waits). An attendance fix with a time also waits for the zone. The server counts the days: the client never does (S10, BR16).
 */
export function toOnBehalfPreviewBody(values: OnBehalfFormValues, timeZone: string | null = null): RequestPermohonanPreviewOnBehalfDTO | null {
    if (values.employee_id.trim() === "") return null;
    if (values.kind === "ATTENDANCE" && !attendanceTimesValid(values, timeZone)) return null;
    const checked = kindFieldsOf(values, timeZone);
    if (!checked.success) return null;
    return { employee_id: checked.data.employee_id, ...toRequestPermohonanPreview(checked.data) };
}

/** The create command without its key. The values must have passed `onBehalfFormSchemaFor` with the same zone. */
export function toOnBehalfCreateCommand(values: z.output<typeof onBehalfFormSchema>, timeZone: string | null = null): PermohonanCreateOnBehalfCommand {
    const checked = RequestPermohonanPreviewOnBehalfSchema.parse({ ...presentTexts(values, timeZone), employee_id: values.employee_id.trim() });
    return {
        ...toRequestPermohonanPreview(checked),
        employee_id: checked.employee_id,
        on_behalf_reason: PermohonanOnBehalfReasonSchema.parse(values.on_behalf_reason),
        ...(values.files.length > 0 ? { files: values.files } : {}),
    };
}
