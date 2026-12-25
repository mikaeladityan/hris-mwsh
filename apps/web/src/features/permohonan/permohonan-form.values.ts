// The form of the own create page (permohonan ui.md → Create, Forms). The form holds text and the files; the wire holds the
// fields of one kind and no empty key. The per-kind checks come from `@hris/shared` (one source, FF02); this file only
// turns "" into a missing key and adds the file checks. No `z.coerce` (FF04). The attendance fix holds local times (JJ:MM) of
// the work date. The wire holds instants, so they turn into instants in the time zone of the work location, the same source
// as the attendance correction form (`@/lib/local-time`). The zone of the phone never counts.
import { PERMOHONAN_KIND_FIELDS, PermohonanKindSchema } from "@hris/shared/permohonan/common.schema";
import {
    RequestPermohonanPreviewSchema,
    toRequestPermohonanPreview,
} from "@hris/shared/permohonan/request.schema";
import { z } from "zod";
import type { RequestPermohonanPreviewDTO, ResponsePermohonanRequestDTO } from "@/lib/contract-types";
import { instantToLocal, localToInstant } from "@/lib/local-time";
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
    "attendance_kind",
    "reason",
] as const;

type TimeField = "proposed_in" | "proposed_out";
const TIME_FIELDS: readonly TimeField[] = ["proposed_in", "proposed_out"];
const TIME_PATTERN = /^([01]\d|2[0-3]):[0-5]\d$/;
/** The proposed times of each sub-kind. A reason sub-kind has none. The API stays the authority on the values (BR10). */
const ATTENDANCE_TIMES: Record<string, readonly TimeField[]> = {
    FORGOT_CLOCK_IN: ["proposed_in"],
    FORGOT_CLOCK_OUT: ["proposed_out"],
    DEVICE_OR_NETWORK_FAILURE: ["proposed_in", "proposed_out"],
};
const timesOf = (attendanceKind: string): readonly TimeField[] => ATTENDANCE_TIMES[attendanceKind] ?? [];

export const PermohonanFileSchema = z.custom<File>((value) => value instanceof File, "Lampiran tidak valid");
const FileSchema = PermohonanFileSchema;

/** The limits of the attachments: count, type, and size. Shared by the own form and the HR form (BR13). */
export function refineAttachmentFiles(files: readonly File[], ctx: Pick<z.RefinementCtx, "addIssue">): void {
    if (files.length > PERMOHONAN_FILE_MAX_COUNT) {
        ctx.addIssue({ code: "custom", path: ["files"], message: `Lampiran paling banyak ${PERMOHONAN_FILE_MAX_COUNT} file` });
    }
    for (const file of files) {
        if (!PERMOHONAN_FILE_TYPES.some((type) => type === file.type)) {
            ctx.addIssue({ code: "custom", path: ["files"], message: "Lampiran harus berupa JPG, PNG, atau PDF" });
            break;
        }
        if (file.size > PERMOHONAN_FILE_MAX_BYTES) {
            ctx.addIssue({ code: "custom", path: ["files"], message: "Ukuran lampiran maksimal 5 MB" });
            break;
        }
    }
}

const FormShape = z.object({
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
    files: z.array(FileSchema),
});

/**
 * The values that hold a text, as the shared schema reads them. An empty text is a missing key. The proposed times of an
 * attendance fix turn into instants of the work zone; a time that does not convert stays out (the form schema reports it).
 */
function presentTexts(values: z.input<typeof FormShape>, timeZone: string | null): Record<string, string> {
    const out: Record<string, string> = { kind: values.kind };
    // The form hides the fields of the other kinds but keeps their values: they never reach the wire.
    const ofKind: readonly string[] = PERMOHONAN_KIND_FIELDS[values.kind];
    for (const field of TEXT_FIELDS) {
        if (field !== "reason" && !ofKind.includes(field)) continue;
        const text = values[field].trim();
        if (text !== "") out[field] = text;
    }
    if (values.kind === "ATTENDANCE" && timeZone !== null) Object.assign(out, attendanceTimeTexts(values, timeZone));
    return out;
}

/** The fields of an attendance fix that hold local times. The HR form on behalf shares them with the own form. */
export interface AttendanceTimeValues {
    work_date: string;
    attendance_kind: string;
    proposed_in: string;
    proposed_out: string;
}

/** The proposed times as instants of the work zone. A time that does not convert stays out (the schema reports it). */
export function attendanceTimeTexts(values: AttendanceTimeValues, timeZone: string): Record<string, string> {
    const out: Record<string, string> = {};
    for (const field of timesOf(values.attendance_kind.trim())) {
        const time = values[field].trim();
        const instant = time === "" ? null : localToInstant(values.work_date.trim(), time, timeZone);
        if (instant !== null) out[field] = instant;
    }
    return out;
}

/** The zone that a form may use now: null while the answer for the chosen date loads (a placeholder) or when it is missing. */
export function formOptionsTimeZone(options: { data?: { time_zone: string }; isPlaceholderData?: boolean }): string | null {
    return options.data && !options.isPlaceholderData ? options.data.time_zone : null;
}

const WORK_DATE_PATTERN =/^\d{4}-\d{2}-\d{2}$/;

/**
 * The `work_date` query of the form options. Only an attendance fix with a complete date asks for the zone of that date;
 * the other kinds need no zone, so they read the options once (the zone of today).
 */
export function formOptionsWorkDate(kind: string, workDate: string): { work_date?: string } {
    const date = workDate.trim();
    return kind === "ATTENDANCE" && WORK_DATE_PATTERN.test(date) ? { work_date: date } : {};
}

/** The checks of the proposed times of an attendance fix: which are needed, their format, and the work zone. */
export function refineAttendanceTimes(values: AttendanceTimeValues, timeZone: string | null, ctx: Pick<z.RefinementCtx, "addIssue">): void {
    const sub = values.attendance_kind.trim();
    const allowed = timesOf(sub);
    for (const field of TIME_FIELDS) {
        const time = values[field].trim();
        if (time === "") {
            if (sub === "FORGOT_CLOCK_IN" || sub === "FORGOT_CLOCK_OUT") {
                if (allowed.includes(field)) ctx.addIssue({ code: "custom", path: [field], message: "Jam wajib diisi" });
            }
            continue;
        }
        if (!allowed.includes(field)) {
            ctx.addIssue({ code: "custom", path: [field], message: "Jam ini tidak dipakai untuk jenis perbaikan ini" });
        } else if (!TIME_PATTERN.test(time)) {
            ctx.addIssue({ code: "custom", path: [field], message: "Jam harus berformat JJ:MM, misalnya 09:30" });
        } else if (timeZone === null) {
            ctx.addIssue({ code: "custom", path: [field], message: "Zona waktu lokasi kerja belum diketahui" });
        } else if (values.work_date.trim() !== "" && localToInstant(values.work_date.trim(), time, timeZone) === null) {
            ctx.addIssue({ code: "custom", path: [field], message: "Tanggal atau jam tidak valid" });
        }
    }
    if (sub === "DEVICE_OR_NETWORK_FAILURE" && values.proposed_in.trim() === "" && values.proposed_out.trim() === "") {
        ctx.addIssue({ code: "custom", path: ["proposed_in"], message: "Isi jam masuk atau jam pulang" });
    }
}

/** True when the proposed times of an attendance fix pass `refineAttendanceTimes`: the preview waits for it. */
export function attendanceTimesValid(values: AttendanceTimeValues, timeZone: string | null): boolean {
    let valid = true;
    refineAttendanceTimes(values, timeZone, {
        addIssue: () => {
            valid = false;
        },
    });
    return valid;
}

/** The form schema for one work zone. `null` is a zone that is not known yet: it refuses a typed time. */
export const permohonanFormSchemaFor = (timeZone: string | null) =>
    FormShape.superRefine((values, ctx) => {
        const checked = RequestPermohonanPreviewSchema.safeParse(presentTexts(values, timeZone));
        if (!checked.success) {
            for (const issue of checked.error.issues) ctx.addIssue({ code: "custom", path: issue.path, message: issue.message });
        }
        if (values.kind === "ATTENDANCE") refineAttendanceTimes(values, timeZone, ctx);
        refineAttachmentFiles(values.files, ctx);
    });
/** The schema while the zone is not known: it serves the two kinds that need no zone. */
export const PermohonanFormSchema = permohonanFormSchemaFor(null);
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
    attendance_kind: "",
    proposed_in: "",
    proposed_out: "",
    reason: "",
    files: [],
});

/**
 * The body of the preview, or null while the form is not valid yet (the preview then waits). The server counts the days:
 * the client never does (S10, BR16). An attendance fix waits for its proposed times and for the work zone.
 */
export function toPermohonanPreviewBody(values: PermohonanFormValues, timeZone: string | null = null): RequestPermohonanPreviewDTO | null {
    if (values.kind === "ATTENDANCE" && !permohonanFormSchemaFor(timeZone).safeParse({ ...values, files: [] }).success) return null;
    const text = RequestPermohonanPreviewSchema.safeParse(presentTexts(values, timeZone));
    return text.success ? toRequestPermohonanPreview(text.data) : null;
}

/** The create command without its key. `previous_request_id` is set for a resubmit only (BR9). */
export function toPermohonanCreateCommand(values: z.output<typeof PermohonanFormSchema>, previousRequestId?: string, timeZone: string | null = null): PermohonanCreateCommand {
    const body = toRequestPermohonanPreview(RequestPermohonanPreviewSchema.parse(presentTexts(values, timeZone)));
    return {
        ...body,
        ...(previousRequestId ? { previous_request_id: previousRequestId } : {}),
        ...(values.files.length > 0 ? { files: values.files } : {}),
    } as PermohonanCreateCommand;
}

/** The first values of a resubmit, from the rejected request. The files are never copied (BR9). Null for a kind this form does not create. */
export function toPermohonanResubmitValues(request: ResponsePermohonanRequestDTO, timeZone: string | null = null): PermohonanFormValues | null {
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
    if (request.kind === "ATTENDANCE" && request.attendance) {
        const { attendance: detail } = request;
        const localTime = (instant: string | null): string => (timeZone === null ? "" : (instantToLocal(instant, timeZone)?.time ?? ""));
        return {
            ...base,
            kind: "ATTENDANCE",
            work_date: detail.work_date,
            attendance_kind: detail.attendance_kind,
            proposed_in: localTime(detail.proposed_in),
            proposed_out: localTime(detail.proposed_out),
            reason,
        };
    }
    return null;
}
