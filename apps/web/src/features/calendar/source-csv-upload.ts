// Browser side of the holiday CSV upload (calendar/api.md endpoint 18, C-AC49). The text goes to one server route of this
// app, never to the API. The route answers with a `BffResult`, so a refusal keeps its status and body like a server function.
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import type { ResponseCalendarSourceCsvDTO } from "@/lib/contract-types";

export const SOURCE_CSV_ROUTE = "/api/calendar/source-csv";

const TOO_LARGE_MESSAGE = "Ukuran file terlalu besar";

const isBffResult = (value: unknown): value is BffResult<Json> =>
    typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

/** Posts the CSV text as `text/csv` and returns the `data` of the answer. */
export async function postSourceCsv(text: string): Promise<ResponseCalendarSourceCsvDTO> {
    const response = await fetch(SOURCE_CSV_ROUTE, {
        method: "POST",
        body: text,
        headers: { "Content-Type": "text/csv" },
        credentials: "same-origin",
    });
    const payload: unknown = await response.json().catch(() => null);
    // reason: `response.json()` is untyped at the fetch boundary; the server route answers with the success data of endpoint 18.
    if (isBffResult(payload)) return unwrapBff(payload) as ResponseCalendarSourceCsvDTO;
    // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
    throw new ApiClientError(response.status, response.status === 413 ? TOO_LARGE_MESSAGE : `Upload gagal (${response.status})`);
}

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
