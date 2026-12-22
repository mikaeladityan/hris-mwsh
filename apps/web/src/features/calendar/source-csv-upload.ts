// The line errors of a refused holiday CSV upload (calendar/api.md endpoint 18, C-AC49). The upload itself is in
// `source-csv.service.ts`.
import { ApiClientError } from "@/lib/api-error";

export type CsvLineError = { line: number; code: string };

const isLineError = (value: unknown): value is CsvLineError =>
    typeof value === "object" && value !== null && "line" in value && "code" in value && typeof value.line === "number" && typeof value.code === "string";

/**
 * The line errors of a 422 answer (`details.errors[]`, api.md endpoint 18). An answer of another shape gives an empty list,
 * and the panel then shows the message of the error.
 */
export function csvLineErrors(error: unknown): CsvLineError[] {
    if (!(error instanceof ApiClientError) || error.status !== 422) return [];
    const body = error.body;
    if (typeof body !== "object" || body === null || !("details" in body)) return [];
    const details = body.details;
    if (typeof details !== "object" || details === null || !("errors" in details) || !Array.isArray(details.errors)) return [];
    return details.errors.filter(isLineError);
}
