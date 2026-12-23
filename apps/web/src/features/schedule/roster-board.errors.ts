import { cellKey } from "./roster-board.cells";

/** The sentence of the page Alert for a save that touched a date with attendance (ui.md → Save error ATTENDANCE_EXISTS, BR34). */
export const ATTENDANCE_EXISTS_MESSAGE = "Tanggal ini sudah punya absensi dan tidak dapat diubah.";

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);

/** The code of an API error body (`{ code }`), or `undefined`. */
export const errorCodeOf = (body: unknown): string | undefined => (isRecord(body) && typeof body.code === "string" ? body.code : undefined);

/**
 * The cells that a 422 `ATTENDANCE_EXISTS` names (BR34): the body lists them in `details` (the API `AppError.Details`) as
 * `{ employee_id, work_date }`. A row of another shape is left out; no cell at all still gives the Alert.
 */
export function attendanceCellsOf(body: unknown): Set<string> {
    const keys = new Set<string>();
    if (!isRecord(body) || !Array.isArray(body.details)) return keys;
    for (const row of body.details) {
        if (isRecord(row) && typeof row.employee_id === "string" && typeof row.work_date === "string") keys.add(cellKey(row.employee_id, row.work_date));
    }
    return keys;
}
