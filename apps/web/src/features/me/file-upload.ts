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

/** Words of the errors that the browser itself makes (no BFF body): a proxy answer, or a body that is too large. */
export interface MultipartMessages {
    tooLarge: string;
    failed: (status: number) => string;
}

/**
 * Posts a multipart `form` to a file route of this app and returns the `data` of the answer as `Json`.
 * The one transport of every upload (FA02): the cookie, the boundary, and the `BffResult` unwrap live here. The caller checks the shape of
 * the data (a success without the expected data is a lost answer, FS12).
 */
export async function postMultipart(path: string, form: FormData, messages: MultipartMessages): Promise<Json> {
    // No manual Content-Type: `fetch` sets the multipart boundary.
    const response = await fetch(path, { method: "POST", body: form, credentials: "same-origin" });
    const payload: unknown = await response.json().catch(() => null);
    if (isBffResult(payload)) return unwrapBff(payload);
    // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
    throw new ApiClientError(response.status, response.status === 413 ? messages.tooLarge : messages.failed(response.status));
}

/** Posts `file` as the multipart field `file` and returns the `data` of the answer. */
export async function postFile<P extends FileRoutePath>(path: P, file: File): Promise<FileRouteData[P]> {
    const form = new FormData();
    form.append("file", file);
    const data = await postMultipart(path, form, { tooLarge: TOO_LARGE_MESSAGE, failed: (status) => `Upload gagal (${status})` });
    // reason: the server route of `path` answers with the success data of `FileRouteData[P]`.
    return data as FileRouteData[P];
}
