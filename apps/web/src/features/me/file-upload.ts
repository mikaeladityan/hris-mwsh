// Browser side of a file upload (ADR 0033 §10). A file travels to one server route of this app, never to the API.
// The route answers with a `BffResult`, so a refusal keeps its status and body like a server function does.
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";

export type FileRoutePath = "/api/files/avatar" | "/api/files/signature";

const TOO_LARGE_MESSAGE = "Ukuran file terlalu besar";

const isBffResult = (value: unknown): value is BffResult<Json> =>
    typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

/** Posts `file` as the multipart field `file` and returns the `data` of the answer. */
export async function postFile(path: FileRoutePath, file: File): Promise<Json> {
    const form = new FormData();
    form.append("file", file);
    // No manual Content-Type: `fetch` sets the multipart boundary.
    const response = await fetch(path, { method: "POST", body: form, credentials: "same-origin" });
    const payload: unknown = await response.json().catch(() => null);
    if (isBffResult(payload)) return unwrapBff(payload);
    // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
    throw new ApiClientError(
        response.status,
        response.status === 413 ? TOO_LARGE_MESSAGE : `Upload gagal (${response.status})`,
    );
}
