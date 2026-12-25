import type { useSetAtom } from "jotai";
import type { FieldValues, UseFormSetError } from "react-hook-form";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import type { errorAtom } from "@/shared/store";

export function reportFormError<T extends FieldValues>(
    error: unknown,
    setError: UseFormSetError<T>,
    setErr: ReturnType<typeof useSetAtom<typeof errorAtom>>,
): void {
    const handled = handleApiFormError(error, setError, {
        onUnmappedIssue: (message) => setErr({ message }),
    });
    if (!handled) {
        setErr({
            message: error instanceof ApiClientError ? error.message : "Terjadi kesalahan. Silakan coba lagi.",
        });
    }
}
