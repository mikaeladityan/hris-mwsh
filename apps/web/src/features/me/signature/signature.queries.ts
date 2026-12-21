import { queryOptions } from "@tanstack/react-query";
import * as signatureService from "./signature.service";

// Below the 60-minute presigned URL TTL (S3_PRESIGNED_TTL_SEC) so a remount gets a fresh URL.
export const SIGNATURE_STALE_TIME_MS = 30 * 60 * 1000;

export const signatureQueries = {
    all: ["me", "signature"] as const,
    detail: () =>
        queryOptions({
            queryKey: ["me", "signature"] as const,
            queryFn: () => signatureService.getSignature(),
            staleTime: SIGNATURE_STALE_TIME_MS,
        }),
};
