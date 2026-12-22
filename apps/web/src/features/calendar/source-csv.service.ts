// Browser side of the holiday CSV upload (calendar/api.md endpoint 18, C-AC49). The text goes to one server route of this
// app, never to the API. The route answers with a `BffResult`, so a refusal keeps its status and body like a server function.
// It is a service file because it holds the one `fetch` of the feature (FA02).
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
