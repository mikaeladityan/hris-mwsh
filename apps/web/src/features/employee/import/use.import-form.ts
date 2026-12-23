import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { IMPORT_FILE_ERROR_MESSAGES, type ImportFileErrorCode } from "@/components/import/import-error-messages";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { apiErrorCode, type ApiClientError } from "@/lib/api-error";
import type {
    RequestEmployeeImportApproveDTO,
    RequestEmployeeImportRejectDTO,
    RequestEmployeeImportSubmitDTO,
    ResponseEmployeeImportBatchDTO,
} from "@/lib/contract-types";
import { hasFieldIssues } from "@/lib/utils/error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { EMPLOYEE_IMPORT_KEY } from "./import.queries";
import * as importService from "./import.service";

/** The Indonesian text of the codes that a person can act on (`employee/api.md` → Import, `ui.md` → Forms). */
const IMPORT_ERROR_TEXT: Readonly<Record<string, string>> = {
    IMPORT_CONTENT_CHANGED: "Isi batch berubah sejak diperiksa. Muat ulang halaman, lalu periksa lagi.",
    IMPORT_NOT_SUBMITTABLE: "Batch belum bisa diajukan. Perbaiki baris yang salah terlebih dahulu.",
    IMPORT_WARNINGS_NOT_ACKNOWLEDGED: "Centang konfirmasi peringatan sebelum mengajukan.",
    IMPORT_PARAMETERS_REQUIRED: "File ini berformat Talenta. Pilih perusahaan dan pola kerja, lalu unggah lagi.",
    FORBIDDEN: "Anda tidak berhak melakukan aksi ini pada batch ini. Hanya pengunggah yang boleh mengajukan, membatalkan, atau mengunduh kredensial.",
};

const CREDENTIALS_GONE_TEXT = "Berkas kredensial sudah diunduh atau kedaluwarsa. Berkas hanya bisa diunduh satu kali.";

/**
 * The text for an import error. The four file codes show the fixed text of the shared map, never the English API message
 * (BR61, AC141). A code without a text keeps the message of the answer.
 */
export function importErrorMessage(error: ApiClientError, context?: "credentials"): string {
    if (context === "credentials" && error.status === 404) return CREDENTIALS_GONE_TEXT;
    if (error.status === 429) return IMPORT_RATE_LIMIT_MESSAGE;
    const code = apiErrorCode(error);
    if (code && Object.hasOwn(IMPORT_FILE_ERROR_MESSAGES, code)) return IMPORT_FILE_ERROR_MESSAGES[code as ImportFileErrorCode];
    if (code && Object.hasOwn(IMPORT_ERROR_TEXT, code)) return IMPORT_ERROR_TEXT[code] ?? error.message;
    return error.message;
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
export type ImportUploadVariables = { file: File; params?: importService.ImportUploadParams };

/**
 * Stage a CSV as a batch. A refusal has no toast: the upload form shows it in its own place, with the header name or
 * the limit (`ui.md` → Forms; DS-M). The caller reads `upload.error`.
 */
export function useFormImportUpload() {
    const qc = useQueryClient();

    const upload = useMutation<ResponseEmployeeImportBatchDTO, ApiClientError, ImportUploadVariables>({
        mutationFn: ({ file, params }) => importService.upload(file, params),
        onSuccess: () => {
            qc.invalidateQueries({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
        },
    });

    return { upload };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** The decisions on one batch. Each answers with the batch in its new state. */
export function useActionImportBatch(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const refresh = () => qc.invalidateQueries({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
    // A 404 or a 409 means the batch moved (a changed hash, another decision, an expiry): reload it with its answer.
    const fail = (error: ApiClientError) => {
        if (!hasFieldIssues(error)) setErr({ message: importErrorMessage(error) });
        if (error.status === 404 || error.status === 409) refresh();
    };
    const done = (title: string, message: string) => {
        setNotif({ title, message });
        refresh();
    };

    const submit = useMutation<ResponseEmployeeImportBatchDTO, ApiClientError, RequestEmployeeImportSubmitDTO>({
        mutationFn: (body) => importService.submit(id, body),
        onSuccess: () => done("Ajukan Impor", "Batch diajukan untuk persetujuan"),
        onError: fail,
    });

    const approve = useMutation<ResponseEmployeeImportBatchDTO, ApiClientError, RequestEmployeeImportApproveDTO>({
        mutationFn: (body) => importService.approve(id, body),
        onSuccess: () => done("Setujui Impor", "Batch disetujui dan sedang dipublikasikan"),
        onError: fail,
    });

    const reject = useMutation<ResponseEmployeeImportBatchDTO, ApiClientError, RequestEmployeeImportRejectDTO>({
        mutationFn: (body) => importService.reject(id, body),
        onSuccess: () => done("Tolak Impor", "Batch ditolak"),
        onError: fail,
    });

    const cancel = useMutation<ResponseEmployeeImportBatchDTO, ApiClientError, void>({
        mutationFn: () => importService.cancel(id),
        onSuccess: () => done("Batalkan Impor", "Batch dibatalkan"),
        onError: fail,
    });

    return { submit, approve, reject, cancel };
}

/**
 * The two CSV downloads. The mutation returns the file; the component saves it. The credential file is one time: after
 * a success or a 404 the batch reloads, so its `credentials_available` flag turns off (BR55).
 */
export function useActionImportDownload() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();

    const template = useMutation<importService.ImportDownload, ApiClientError, void>({
        mutationFn: () => importService.downloadTemplate(),
        onError: (error) => setErr({ message: importErrorMessage(error) }),
    });

    const credentials = useMutation<importService.ImportDownload, ApiClientError, string>({
        mutationFn: (batchId) => importService.downloadCredentials(batchId),
        onSuccess: () => {
            setNotif({ title: "Unduh Kredensial", message: "Berkas kredensial diunduh. Simpan di tempat aman; berkas tidak bisa diunduh lagi." });
            qc.invalidateQueries({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
        },
        onError: (error) => {
            setErr({ message: importErrorMessage(error, "credentials") });
            if (error.status === 404 || error.status === 409) qc.invalidateQueries({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
        },
    });

    return { template, credentials };
}
