// Browser side of the create with files (ADR 0033 §10, permohonan BR13). The files travel between the browser and one server
// route of this app, never to the API. The route answers with a `BffResult`, so a refusal keeps its status and code
// (`ATTACHMENT_REQUIRED`, `BACKDATE_LIMIT`). A network failure is not an `ApiClientError`: the answer is lost, and the
// caller treats the outcome as unknown (FS12). The files live in memory only.
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import type { RequestPermohonanCreateDTO, ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const CREATE_ROUTE = "/api/permohonan/me/requests";
const TOO_LARGE_MESSAGE = "Ukuran lampiran terlalu besar";

const isBffResult = (value: unknown): value is BffResult<Json> =>
    typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

/** Posts the create as multipart: one `payload` part (JSON) and the `files` parts. Returns the stored request. */
export async function postCreateWithFiles(body: RequestPermohonanCreateDTO, files: readonly File[]): Promise<ResponsePermohonanRequestDTO> {
    const form = new FormData();
    form.append("payload", JSON.stringify(body));
    for (const file of files) form.append("files", file);
    // No manual Content-Type: `fetch` sets the multipart boundary.
    const response = await fetch(CREATE_ROUTE, { method: "POST", body: form, credentials: "same-origin" });
    const payload: unknown = await response.json().catch(() => null);
    // reason: `response.json()` is untyped at the fetch boundary; the route answers with the data of the contract.
    if (isBffResult(payload)) return unwrapBff(payload) as ResponsePermohonanRequestDTO;
    // A proxy or the CSRF check answered with text or HTML: there is no BFF body to read.
    throw new ApiClientError(response.status, response.status === 413 ? TOO_LARGE_MESSAGE : `Permohonan gagal dikirim (${response.status})`);
}
