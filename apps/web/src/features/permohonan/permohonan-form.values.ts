// The form of the own create page (permohonan ui.md → Create, Forms). The form holds text and the files; the wire holds the
// fields of one kind and no empty key. The per-kind checks come from `@hris/shared` (one source, FF02); this file only
// turns "" into a missing key and adds the file checks. No `z.coerce` (FF04). The attendance fix is not a form here: its
// proposed times need a zone that the contract does not name (see the T114 report).
import {
    RequestPermohonanPreviewSchema,
    toRequestPermohonanPreview,
} from "@hris/shared/permohonan/request.schema";
import { z } from "zod";
import type { RequestPermohonanPreviewDTO, ResponsePermohonanRequestDTO } from "@/lib/contract-types";
import type { PermohonanCreateCommand } from "./use.permohonan";

const MIB = 1024 * 1024;
export const PERMOHONAN_FILE_MAX_COUNT = 3;
export const PERMOHONAN_FILE_MAX_BYTES = 5 * MIB;
export const PERMOHONAN_FILE_TYPES = ["image/jpeg", "image/png", "application/pdf"] as const;
/** The `accept` attribute of the file field. */
export const PERMOHONAN_FILE_ACCEPT = ".jpg,.jpeg,.png,.pdf,image/jpeg,image/png,application/pdf";

const TEXT_FIELDS = [
    "leave_type_id",
    "start_date",
    "end_date",
    "day_part",
    "work_date",
    "change_kind",
    "custom_start",
    "custom_end",
    "reason",
] as const;

const FileSchema = z.custom<File>((value) => value instanceof File, "Lampiran tidak valid");

const FormShape = z.object({
    kind: z.enum(["TIME_OFF", "DAY_CHANGE"], { message: "Jenis permohonan wajib dipilih" }),
    leave_type_id: z.string(),
    start_date: z.string(),
    end_date: z.string(),
    day_part: z.string(),
    work_date: z.string(),
    change_kind: z.string(),
    custom_start: z.string(),
    custom_end: z.string(),
    reason: z.string(),
    files: z.array(FileSchema),
});

/** The values that hold a text, as the shared schema reads them. An empty text is a missing key. */
function presentTexts(values: z.input<typeof FormShape>): Record<string, string> {
    const out: Record<string, string> = { kind: values.kind };
    for (const field of TEXT_FIELDS) {
        const text = values[field].trim();
        if (text !== "") out[field] = text;
    }
    return out;
}

export const PermohonanFormSchema = FormShape.superRefine((values, ctx) => {
    const checked = RequestPermohonanPreviewSchema.safeParse(presentTexts(values));
    if (!checked.success) {
        for (const issue of checked.error.issues) ctx.addIssue({ code: "custom", path: issue.path, message: issue.message });
    }
    if (values.files.length > PERMOHONAN_FILE_MAX_COUNT) {
        ctx.addIssue({ code: "custom", path: ["files"], message: `Lampiran paling banyak ${PERMOHONAN_FILE_MAX_COUNT} file` });
    }
    for (const file of values.files) {
        if (!PERMOHONAN_FILE_TYPES.some((type) => type === file.type)) {
            ctx.addIssue({ code: "custom", path: ["files"], message: "Lampiran harus berupa JPG, PNG, atau PDF" });
            break;
        }
        if (file.size > PERMOHONAN_FILE_MAX_BYTES) {
            ctx.addIssue({ code: "custom", path: ["files"], message: "Ukuran lampiran maksimal 5 MB" });
            break;
        }
    }
});
export type PermohonanFormValues = z.input<typeof FormShape>;

export const permohonanFormDefaults = (): PermohonanFormValues => ({
    kind: "TIME_OFF",
    leave_type_id: "",
    start_date: "",
    end_date: "",
    day_part: "",
    work_date: "",
    change_kind: "",
    custom_start: "",
    custom_end: "",
    reason: "",
    files: [],
});

/**
 * The body of the preview, or null while the form is not valid yet (the preview then waits). The server counts the days:
 * the client never does (S10, BR16).
 */
export function toPermohonanPreviewBody(values: PermohonanFormValues): RequestPermohonanPreviewDTO | null {
    const text = RequestPermohonanPreviewSchema.safeParse(presentTexts(values));
    return text.success ? toRequestPermohonanPreview(text.data) : null;
}

/** The create command without its key. `previous_request_id` is set for a resubmit only (BR9). */
export function toPermohonanCreateCommand(values: z.output<typeof PermohonanFormSchema>, previousRequestId?: string): PermohonanCreateCommand {
    const body = toRequestPermohonanPreview(RequestPermohonanPreviewSchema.parse(presentTexts(values)));
    return {
        ...body,
        ...(previousRequestId ? { previous_request_id: previousRequestId } : {}),
        ...(values.files.length > 0 ? { files: values.files } : {}),
    } as PermohonanCreateCommand;
}

/** The first values of a resubmit, from the rejected request. The files are never copied (BR9). Null for a kind this form does not create. */
export function toPermohonanResubmitValues(request: ResponsePermohonanRequestDTO): PermohonanFormValues | null {
    const base = permohonanFormDefaults();
    const reason = request.reason ?? "";
    if (request.kind === "TIME_OFF" && request.time_off) {
        const { time_off: detail } = request;
        return { ...base, kind: "TIME_OFF", leave_type_id: detail.leave_type_id, start_date: detail.start_date, end_date: detail.end_date, day_part: detail.day_part, reason };
    }
    if (request.kind === "DAY_CHANGE" && request.day_change) {
        const { day_change: detail } = request;
        return {
            ...base,
            kind: "DAY_CHANGE",
            work_date: detail.work_date,
            change_kind: detail.change_kind,
            custom_start: detail.custom_start ?? "",
            custom_end: detail.custom_end ?? "",
            reason,
        };
    }
    return null;
}
