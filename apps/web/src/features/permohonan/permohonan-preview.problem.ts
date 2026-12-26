// What a rule answer of the preview means for the form (permohonan ui.md → Forms, Backdate refusal). A 422 of the preview is
// a broken rule, not a failure of the page: it shows at the field that the rule is about, and `Ajukan` waits.
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { BACKDATE_MESSAGE } from "./permohonan.labels";

export type PreviewField = "leave_type_id" | "start_date" | "work_date";
export interface PreviewProblem {
    /** The field that shows the message. Null: the message shows in an `Alert` above the form. */
    field: PreviewField | null;
    message: string;
}

// `PATTERN_NOT_ALLOWED` is about the pattern of a day change, not about one date: it shows in the banner (ui.md → Forms).
const DATE_CODES = ["OVERLAP", "NO_WORK_DAY", "DATE_PAST", "DEADLINE_PASSED"];

/**
 * The problem of a preview error, or null for an error that is not a rule answer (the form then shows a load message).
 * `DUPLICATE_REQUEST` of an attendance fix has no field: it shows in the banner (permohonan ui.md → Forms).
 */
export function previewProblem(error: unknown, kind: "TIME_OFF" | "DAY_CHANGE" | "ATTENDANCE"): PreviewProblem | null {
    if (!(error instanceof ApiClientError) || error.status !== 422) return null;
    const code = apiErrorCode(error);
    const dateField: PreviewField = kind === "TIME_OFF" ? "start_date" : "work_date";
    if (code === "BACKDATE_LIMIT") return { field: dateField, message: BACKDATE_MESSAGE };
    if (code === "TYPE_NOT_ALLOWED") return { field: "leave_type_id", message: error.message };
    if (code !== undefined && DATE_CODES.includes(code)) return { field: dateField, message: error.message };
    return { field: null, message: error.message };
}
