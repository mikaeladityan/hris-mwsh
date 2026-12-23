// Browser side of a CSV import upload (ADR 0033 §10). A berkas travels to one server route of this app, never to the API.
// Like `postFile` of `features/me/file-upload.ts`, but generic over the success data, because each module answers
// with its own preview. The route answers with a `BffResult`, so a refusal keeps its status and body.
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";

const TOO_LARGE_MESSAGE = "Berkas melebihi batas ukuran";

const isBffResult = (value: unknown): value is BffResult<Json> =>
    typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

/**
 * Posts `file` as the multipart field `file`, plus the optional text `fields` that the route rule declares, and returns
 * the `data` of the answer. `TData` is the preview type of the module (a shared contract schema).
 */
export async function uploadCsv<TData>(path: string, file: File, fields: Record<string, string> = {}): Promise<TData> {
    const form = new FormData();
    form.append("file", file);
    for (const [name, value] of Object.entries(fields)) form.append(name, value);
    // No manual Content-Type: `fetch` sets the multipart boundary.
    const response = await fetch(path, { method: "POST", body: form, credentials: "same-origin" });
    const payload: unknown = await response.json().catch(() => null);
    // reason: `response.json()` is untyped at the fetch boundary; the server route of `path` answers with `TData`.
    if (isBffResult(payload)) return unwrapBff(payload) as TData;
    // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
    throw new ApiClientError(
        response.status,
        response.status === 413 ? TOO_LARGE_MESSAGE : `Unggah gagal (${response.status})`,
    );
}
