import { QUIET_HOURS_TIME_OF_DAY_PATTERN, QUIET_HOURS_TIME_ZONE_PATTERN } from "@hris/shared/settings/quiet-hours.schema";
import { ApiClientError } from "@/lib/api-error";
import type { RequestSettingsVersionDTO } from "@/lib/contract-types";

/** The value of the Settings parameter `notification.quiet_hours` (`docs/modules/notification/data.md`). */
export interface QuietHoursValue {
    enabled: boolean;
    start: string;
    end: string;
    time_zone: string;
}

/** The fields of the form that the server may name in a 422 (BR60). */
export type QuietHoursFormField = "effective_from" | "reason";

const FORM_FIELDS: readonly string[] = ["effective_from", "reason"];

const VALUE_PROPERTIES: readonly string[] = ["enabled", "start", "end", "time_zone"];

/**
 * Reads a stored value with the rules of the worker (BR54, AC84): exactly the four properties, no more and no
 * other name, a `HH:MM` time, different start and end, and a zone name of the right form. A value that breaks
 * a rule gives `null`: quiet hours do not apply, and the page says so.
 */
export function parseQuietHoursValue(value: unknown): QuietHoursValue | null {
    if (typeof value !== "object" || value === null || Array.isArray(value)) return null;
    const names = Object.keys(value);
    if (names.length !== VALUE_PROPERTIES.length || !VALUE_PROPERTIES.every((name) => names.includes(name))) return null;
    const { enabled, start, end, time_zone } = value as Record<string, unknown>;
    if (typeof enabled !== "boolean" || typeof start !== "string" || typeof end !== "string" || typeof time_zone !== "string") {
        return null;
    }
    if (!QUIET_HOURS_TIME_OF_DAY_PATTERN.test(start) || !QUIET_HOURS_TIME_OF_DAY_PATTERN.test(end) || start === end) return null;
    if (time_zone.length > 64 || !QUIET_HOURS_TIME_ZONE_PATTERN.test(time_zone) || time_zone.toLowerCase() === "local") return null;
    if (!canLoadZone(time_zone)) return null;
    return { enabled, start, end, time_zone };
}

/**
 * The worker loads the zone with `time.LoadLocation` and sends at once when that fails (BR50, BR54). The browser
 * cannot call Go, so it asks its own time zone database: `Intl` throws a `RangeError` for a name it does not know,
 * such as `Mars/Base`. This is the closest client check. The server `Check` hook already refuses such a name at write time.
 */
function canLoadZone(name: string): boolean {
    try {
        new Intl.DateTimeFormat("en-US", { timeZone: name });
        return true;
    } catch {
        return false;
    }
}

const clock = (time: string): string => time.replace(":", ".");

/** The text of the summary: "Aktif, 22.00 sampai 06.00 (Asia/Jakarta)", "Tidak aktif", or "Belum diatur". */
export function formatQuietHoursSummary(value: QuietHoursValue | null): string {
    if (!value) return "Belum diatur";
    if (!value.enabled) return "Tidak aktif";
    return `Aktif, ${clock(value.start)} sampai ${clock(value.end)} (${value.time_zone})`;
}

export interface QuietHoursFormValues {
    enabled: boolean;
    start: string;
    end: string;
    time_zone: string;
    effective_from: string;
    reason: string;
}

/** Form values → the version body of the global scope. The command hook adds the `idempotency_key`. */
export function toQuietHoursBody(values: QuietHoursFormValues): Omit<RequestSettingsVersionDTO, "idempotency_key"> {
    return {
        scope_level: "global",
        scope_id: null,
        value: { enabled: values.enabled, start: values.start, end: values.end, time_zone: values.time_zone },
        effective_from: values.effective_from,
        reason: values.reason,
    };
}

export interface QuietHoursIssues {
    /** An issue that names a form field: it shows under that field. */
    fields: { name: QuietHoursFormField; message: string }[];
    /** Every other issue, for example the generic one on `value`: it shows in the form-level `Alert` (BR60). */
    form: string[];
}

/**
 * Splits the issues of a 400 or 422 answer. The `Check` hook of Settings names no inner field, so a refusal of
 * the value has the location `value` and goes to the form level. Only `effective_from` and `reason` map to a field.
 * It returns `null` when the error holds no issue.
 */
export function splitQuietHoursIssues(error: unknown): QuietHoursIssues | null {
    if (!(error instanceof ApiClientError) || (error.status !== 400 && error.status !== 422)) return null;
    const body: unknown = error.body;
    const details = typeof body === "object" && body !== null && "details" in body ? (body as { details: unknown }).details : undefined;
    if (!Array.isArray(details)) return null;
    const result: QuietHoursIssues = { fields: [], form: [] };
    for (const issue of details) {
        if (typeof issue !== "object" || issue === null) continue;
        const { path, message } = issue as { path?: unknown; message?: unknown };
        if (typeof message !== "string") continue;
        const first = Array.isArray(path) ? path[0] : path;
        if (typeof first === "string" && FORM_FIELDS.includes(first)) {
            result.fields.push({ name: first as QuietHoursFormField, message });
        } else {
            result.form.push(message);
        }
    }
    return result.fields.length + result.form.length > 0 ? result : null;
}
