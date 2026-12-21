import { useCallback, useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import * as signatureService from "./signature.service";
import { signatureQueries } from "./signature.queries";
import { errorAtom, notificationAtom } from "@/shared/store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseSignatureDTO } from "@hris/shared/me/signature/signature.schema";

export function useSignature() {
    return useQuery(signatureQueries.detail());
}

export function useFormSignature() {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const queryClient = useQueryClient();

    const uploadSignature = useMutation<ResponseSignatureDTO, ApiClientError, File>({
        mutationFn: (file) => signatureService.uploadSignature(file),
        onSuccess: () => {
            setNotif({ title: "Upload Tanda Tangan", message: "Berhasil menyimpan tanda tangan" });
            queryClient.invalidateQueries({ queryKey: signatureQueries.all });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const deleteSignature = useMutation<void, ApiClientError, void>({
        mutationFn: () => signatureService.deleteSignature(),
        onSuccess: () => {
            setNotif({ title: "Hapus Tanda Tangan", message: "Berhasil menghapus tanda tangan" });
            queryClient.invalidateQueries({ queryKey: signatureQueries.all });
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { uploadSignature, deleteSignature };
}

/**
 * Guard keyed by signature id, not URL: every refetch yields a new presigned URL,
 * so a per-URL guard would retry forever when S3 is unreachable.
 */
export function nextImageErrorAction(
    retriedId: string | null,
    currentId: string,
): "refetch" | "fail" {
    return retriedId === currentId ? "fail" : "refetch";
}

export function useSignatureImageRetry(
    signatureId: string | undefined,
    refetch: () => void,
) {
    const retriedIdRef = useRef<string | null>(null);
    const [imageFailed, setImageFailed] = useState(false);

    useEffect(() => {
        setImageFailed(false);
    }, [signatureId]);

    const onImageError = useCallback(() => {
        if (!signatureId) return;
        if (nextImageErrorAction(retriedIdRef.current, signatureId) === "refetch") {
            retriedIdRef.current = signatureId;
            void refetch();
            return;
        }
        setImageFailed(true);
    }, [signatureId, refetch]);

    const resetImageRetry = useCallback(() => {
        retriedIdRef.current = null;
        setImageFailed(false);
    }, []);

    return { imageFailed, onImageError, resetImageRetry };
}
