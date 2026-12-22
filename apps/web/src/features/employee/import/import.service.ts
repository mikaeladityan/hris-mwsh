import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import type {
    RequestEmployeeImportApproveDTO,
    RequestEmployeeImportRejectDTO,
    RequestEmployeeImportSubmitDTO,
    ResponseEmployeeImportBatchDTO,
    ResponseEmployeeImportBatchListDTO,
    ResponseEmployeeImportConfigDTO,
    ResponseEmployeeImportRowListDTO,
} from "@/lib/contract-types";
import {
    toEmployeeImportBatchQuery,
    toEmployeeImportRowQuery,
    type QueryEmployeeImportBatchDTO,
    type QueryEmployeeImportRowDTO,
} from "@hris/shared/employee/employee-import-query.schema";
import {
    importApproveFn,
    importCancelFn,
    importConfigFn,
    importDetailFn,
    importListFn,
    importRejectFn,
    importRowsFn,
    importSubmitFn,
} from "./import.functions";

// ── JSON endpoints (server functions) ─────────────────────────────────────────
export const config = async (): Promise<ResponseEmployeeImportConfigDTO> => unwrapBff(await importConfigFn({ data: {} }));

export const listBatches = async (params: QueryEmployeeImportBatchDTO = {}): Promise<ResponseEmployeeImportBatchListDTO> =>
    unwrapBff(await importListFn({ data: { query: toEmployeeImportBatchQuery(params) } }));

export const detail = async (id: string): Promise<ResponseEmployeeImportBatchDTO> =>
    unwrapBff(await importDetailFn({ data: { params: { id } } }));

export const rows = async (id: string, params: QueryEmployeeImportRowDTO = {}): Promise<ResponseEmployeeImportRowListDTO> =>
    unwrapBff(await importRowsFn({ data: { params: { id }, query: toEmployeeImportRowQuery(params) } }));

export const submit = async (id: string, body: RequestEmployeeImportSubmitDTO): Promise<ResponseEmployeeImportBatchDTO> =>
    unwrapBff(await importSubmitFn({ data: { params: { id }, body } }));

export const approve = async (id: string, body: RequestEmployeeImportApproveDTO): Promise<ResponseEmployeeImportBatchDTO> =>
    unwrapBff(await importApproveFn({ data: { params: { id }, body } }));

export const reject = async (id: string, body: RequestEmployeeImportRejectDTO): Promise<ResponseEmployeeImportBatchDTO> =>
    unwrapBff(await importRejectFn({ data: { params: { id }, body } }));

export const cancel = async (id: string): Promise<ResponseEmployeeImportBatchDTO> =>
    unwrapBff(await importCancelFn({ data: { params: { id } } }));

// ── File routes (ADR 0033 §10) ────────────────────────────────────────────────
// A file never goes through a server function. The routes answer with a `BffResult` for a refusal, so a failure keeps
// its status and body like a server function does.
const UPLOAD_PATH = "/api/files/employee-import";
const TEMPLATE_PATH = "/api/files/employee-import-template";
const CREDENTIALS_PATH = "/api/files/employee-import-credentials";
const TOO_LARGE_MESSAGE = "Ukuran file melebihi batas";
const TEMPLATE_FILENAME = "template-impor-karyawan.csv";
const CREDENTIALS_FILENAME = "kredensial-impor-karyawan.csv";

/** The Talenta fields of the upload. Both are used for a Talenta file only (BR45). */
export type ImportUploadParams = { company_code?: string; work_arrangement?: string };
/** A downloaded file: the browser saves the blob under `filename`. */
export type ImportDownload = { blob: Blob; filename: string };

const isBffResult = (value: unknown): value is BffResult<Json> =>
    typeof value === "object" && value !== null && "ok" in value && typeof value.ok === "boolean";

/** Throws the `ApiClientError` of a refused file route answer. A proxy answer with no BFF body gets a status message. */
async function throwFromRefusal(response: Response): Promise<never> {
    const payload: unknown = await response.json().catch(() => null);
    if (isBffResult(payload)) unwrapBff(payload);
    throw new ApiClientError(response.status, response.status === 413 ? TOO_LARGE_MESSAGE : `Permintaan gagal (${response.status})`);
}

const filenameOf = (response: Response, fallback: string): string => {
    const match = /filename="?([^";]+)"?/i.exec(response.headers.get("Content-Disposition") ?? "");
    return match?.[1] ?? fallback;
};

async function readDownload(response: Response, fallback: string): Promise<ImportDownload> {
    if (!response.ok) return throwFromRefusal(response);
    return { blob: await response.blob(), filename: filenameOf(response, fallback) };
}

/** Stage one CSV as a batch (BR24). The server checks the file; row errors are not an HTTP error (BR28). */
export async function upload(file: File, params: ImportUploadParams = {}): Promise<ResponseEmployeeImportBatchDTO> {
    const form = new FormData();
    form.append("file", file);
    if (params.company_code) form.append("company_code", params.company_code);
    if (params.work_arrangement) form.append("work_arrangement", params.work_arrangement);
    // No manual Content-Type: `fetch` sets the multipart boundary.
    const response = await fetch(UPLOAD_PATH, { method: "POST", body: form, credentials: "same-origin" });
    if (!response.ok) return throwFromRefusal(response);
    const payload: unknown = await response.json().catch(() => null);
    if (!isBffResult(payload)) throw new ApiClientError(response.status, `Permintaan gagal (${response.status})`);
    // reason: `response.json()` is untyped at the fetch boundary; the route answers with the batch of `employeeImportUpload`.
    return unwrapBff(payload) as ResponseEmployeeImportBatchDTO;
}

/** The CSV template (BR26, BR27). */
export const downloadTemplate = async (): Promise<ImportDownload> =>
    readDownload(await fetch(TEMPLATE_PATH, { method: "GET", credentials: "same-origin" }), TEMPLATE_FILENAME);

/** The one-time credential file of a published batch (BR55). The first success deletes it; a second call answers 404. */
export const downloadCredentials = async (batchId: string): Promise<ImportDownload> =>
    readDownload(
        await fetch(`${CREDENTIALS_PATH}?batch=${encodeURIComponent(batchId)}`, { method: "POST", credentials: "same-origin" }),
        CREDENTIALS_FILENAME,
    );
