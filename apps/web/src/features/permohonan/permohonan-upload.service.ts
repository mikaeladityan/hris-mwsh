// Browser side of the create with files (ADR 0033 §10, permohonan BR13). The files travel between the browser and one server
// route of this app, never to the API. The route answers with a `BffResult`, so a refusal keeps its status and code
// (`ATTACHMENT_REQUIRED`, `BACKDATE_LIMIT`). A network failure is not an `ApiClientError`: the answer is lost, and the
// caller treats the outcome as unknown (FS12). The files live in memory only. The transport is the shared `postMultipart` (FA02).
import { postMultipart } from "@/features/me/file-upload";
import type { RequestPermohonanCreateDTO, RequestPermohonanCreateOnBehalfDTO, ResponsePermohonanRequestDTO } from "@/lib/contract-types";

const OWN_CREATE_ROUTE = "/api/permohonan/me/requests";
const ON_BEHALF_CREATE_ROUTE = "/api/permohonan/requests";
const MESSAGES = { tooLarge: "Ukuran lampiran terlalu besar", failed: (status: number) => `Permohonan gagal dikirim (${status})` };

/** The stored request has at least its id. An answer of `{ ok: true }` without it is not a confirmation (tofe-r1-s29-F2). */
const isStoredRequest = (value: unknown): value is ResponsePermohonanRequestDTO =>
    typeof value === "object" && value !== null && "id" in value && typeof value.id === "string" && value.id !== "";

/**
 * Posts the create as multipart: one `payload` part (JSON) and the `files` parts. Returns the stored request.
 * A success without the stored request throws a plain `Error`: the outcome is then unknown, and the caller keeps the
 * payload, the files, and the key for `Kirim Ulang` (FS12).
 */
async function postCreate(route: string, body: RequestPermohonanCreateDTO | RequestPermohonanCreateOnBehalfDTO, files: readonly File[]): Promise<ResponsePermohonanRequestDTO> {
    const form = new FormData();
    form.append("payload", JSON.stringify(body));
    for (const file of files) form.append("files", file);
    const data = await postMultipart(route, form, MESSAGES);
    if (!isStoredRequest(data)) throw new Error("Jawaban pengiriman permohonan tidak lengkap");
    return data;
}

export const postCreateWithFiles = (body: RequestPermohonanCreateDTO, files: readonly File[]): Promise<ResponsePermohonanRequestDTO> =>
    postCreate(OWN_CREATE_ROUTE, body, files);

/** HR on behalf of an employee: the same multipart to the HR route, which forwards to `POST /api/app/permohonan/requests`. */
export const postCreateOnBehalfWithFiles = (body: RequestPermohonanCreateOnBehalfDTO, files: readonly File[]): Promise<ResponsePermohonanRequestDTO> =>
    postCreate(ON_BEHALF_CREATE_ROUTE, body, files);
