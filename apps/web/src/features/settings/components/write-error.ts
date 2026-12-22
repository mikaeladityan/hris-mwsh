import type { FieldValues, Path, UseFormSetError } from "react-hook-form";
import { ACT_AS_BLOCKED_MESSAGE, ApiClientError, apiErrorCode } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";

interface Options<T extends FieldValues> {
    setFieldError: UseFormSetError<T>;
    setToast: (toast: { message: string; details: [] }) => void;
    /** Shown when the error is not one that a rule below names. */
    fallback: string;
    /** An issue without a field goes here; without it, to a toast. */
    onFormMessage?: (message: string) => void;
    /** A 403 shows under this field, not as a toast. */
    forbidden?: { field: Path<T>; message: string };
    /** A 409 means the data changed under the writer: the caller reloads it. */
    onConflict?: () => void;
    /** A 409 that is not a reused idempotency key shows under this field (a duplicate code), not as a toast. */
    conflictField?: { field: Path<T>; message: string };
}

/** Maps the failure of a Settings write (`ui.md` → Forms): 422 to fields, then 403, 404, 409, and the act-as block. */
export function reportSettingsWriteError<T extends FieldValues>(error: unknown, options: Options<T>): void {
    const messages: string[] = [];
    if (handleApiFormError(error, options.setFieldError, { onUnmappedIssue: (message) => messages.push(message) })) {
        const message = messages.join(" ");
        if (message) (options.onFormMessage ?? ((text: string) => options.setToast({ message: text, details: [] })))(message);
        return;
    }
    if (error instanceof ApiClientError) {
        if (apiErrorCode(error) === "ACT_AS_BLOCKED") return options.setToast({ message: ACT_AS_BLOCKED_MESSAGE, details: [] });
        if (error.status === 403 && options.forbidden) {
            return options.setFieldError(options.forbidden.field, { type: "server", message: options.forbidden.message });
        }
        if (error.status === 404) return options.setToast({ message: "Target tidak ditemukan atau di luar akses Anda.", details: [] });
        if (error.status === 409 && options.conflictField && apiErrorCode(error) !== "IDEMPOTENCY_KEY_REUSED") {
            return options.setFieldError(options.conflictField.field, { type: "server", message: options.conflictField.message });
        }
        if (error.status === 409) {
            options.onConflict?.();
            return options.setToast({ message: "Data berubah saat Anda menyimpan. Periksa daftar versi, lalu coba lagi.", details: [] });
        }
    }
    options.setToast({ message: error instanceof Error ? error.message : options.fallback, details: [] });
}
