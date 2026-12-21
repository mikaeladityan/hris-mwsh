// Browser side of a file upload (ADR 0033 §10). A file travels to one server route of this app, never to the API.
// The route answers with a `BffResult`, so a refusal keeps its status and body like a server function does.
import { ApiClientError } from "@/lib/api-error";
import type { SuccessData } from "@/lib/api.server";
import { unwrapBff, type BffResult, type Json, type Wire } from "@/lib/bff-result";

export type FileRoutePath = "/api/files/avatar" | "/api/files/signature";

const TOO_LARGE_MESSAGE = "Ukuran file terlalu besar";

const isBffResult = (value: unknown): value is BffResult<Json> =>
    typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

/** The success data of the contract operation that each file route forwards to (`file-route.server.ts` → `FILE_RULES`). */
export type FileRouteData = {
    "/api/files/avatar": Wire<SuccessData<"/api/app/me/photo", "post">>;
    "/api/files/signature": Wire<SuccessData<"/api/app/me/signature", "post">>;
};

/** Posts `file` as the multipart field `file` and returns the `data` of the answer. */
export async function postFile<P extends FileRoutePath>(path: P, file: File): Promise<FileRouteData[P]> {
    const form = new FormData();
    form.append("file", file);
    // No manual Content-Type: `fetch` sets the multipart boundary.
    const response = await fetch(path, { method: "POST", body: form, credentials: "same-origin" });
    const payload: unknown = await response.json().catch(() => null);
    // reason: `response.json()` is untyped at the fetch boundary; the server route of `path` answers with the success data of `FileRouteData[P]`.
    if (isBffResult(payload)) return unwrapBff(payload) as FileRouteData[P];
    // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
    throw new ApiClientError(
        response.status,
        response.status === 413 ? TOO_LARGE_MESSAGE : `Upload gagal (${response.status})`,
    );
}
