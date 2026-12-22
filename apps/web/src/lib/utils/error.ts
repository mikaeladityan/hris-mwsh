import type { SetStateAction, Dispatch } from "react";
import type { ErrorState } from "@/shared/store";
import { ApiError } from "./api.error";
import { ApiClientError } from "../api-error";
import type { UseFormSetError, FieldValues, Path } from "react-hook-form";

export type ResponseError = {
    status: number;
    response: {
        data: {
            message: string;
            details?: Array<{ path: string | string[]; message: string }>;
        };
    };
};

export function FetchError(
    err: ResponseError | ApiClientError,
    setErr: Dispatch<SetStateAction<ErrorState>>,
) {
    if (err instanceof ApiError) {
        if (err.status === 429) {
            setErr({
                message: "Anda terlalu sering melakukan permintaan, coba lagi setelah 5 menit",
            });
            return;
        }
        setErr({ message: err.message });
        return;
    }

    // Service melempar ApiClientError (bukan bentuk axios err.response) — message = pesan backend
    if (err instanceof ApiClientError) {
        if (err.status === 429) {
            setErr({
                message: "Anda terlalu sering melakukan permintaan, coba lagi setelah 5 menit",
            });
            return;
        }
        const body = err.body as
            | { details?: Array<{ path: string | string[]; message: string }> }
            | null
            | undefined;
        setErr({
            message: err.message || "Terjadi kesalahan. Silakan coba lagi.",
            details: body?.details?.map((d) => ({
                path: Array.isArray(d.path) ? d.path.join(".") : d.path,
                message: d.message,
            })),
        });
        return;
    }

    setErr({
        message: err.response?.data?.message || "Terjadi kesalahan. Silakan coba lagi.",
        details: err.response?.data?.details?.map((d) => ({
            path: Array.isArray(d.path) ? d.path.join(".") : d.path,
            message: d.message,
        })),
    });
}

/**
 * Maps backend validation errors (400) to react-hook-form fields.
 * Expects ApiClientError with body.details containing Zod-like issues.
 */
export function handleApiFormError<T extends FieldValues>(
    error: unknown,
    setError: UseFormSetError<T>,
    options?: {
        onUnmappedIssue?: (message: string) => void;
        mapPath?: (path: string | Array<string | number>) => Path<T> | null;
    },
): boolean {
    const isValidationStatus =
        error instanceof ApiClientError && (error.status === 400 || error.status === 422);
    if (!(error instanceof ApiClientError) || !isValidationStatus || !hasValidationDetails(error.body)) {
        return false;
    }

    let handled = false;
    for (const issue of error.body.details) {
        if (!isValidationIssue(issue)) continue;
        const path = Array.isArray(issue.path) ? issue.path.join(".") : issue.path;
        const mappedPath = options?.mapPath?.(issue.path) ?? (path && path.split(".").every(Boolean) ? path as Path<T> : null);
        if (mappedPath) {
            setError(mappedPath, { type: "server", message: issue.message });
            handled = true;
        } else if (options?.onUnmappedIssue) {
            options.onUnmappedIssue(issue.message);
            handled = true;
        }
    }
    return handled;
}

/**
 * True when a 400 or 422 answer carries validation issues, so `handleApiFormError` can show them on the form.
 * A write hook skips its toast only for such an answer. A rule answer without details (an invalid transition, a final
 * state) has no field: the hook toasts it, and that is its one channel (DS-M).
 */
export function hasFieldIssues(error: unknown): boolean {
    return (
        error instanceof ApiClientError &&
        (error.status === 400 || error.status === 422) &&
        hasValidationDetails(error.body) &&
        error.body.details.some(isValidationIssue)
    );
}

type ValidationIssue = { path: string | Array<string | number>; message: string };

function hasValidationDetails(body: unknown): body is { details: unknown[] } {
    if (typeof body !== "object" || body === null || !("details" in body)) {
        return false;
    }
    const details: unknown = body.details;
    return Array.isArray(details);
}

function isValidationIssue(issue: unknown): issue is ValidationIssue {
    return (
        typeof issue === "object" &&
        issue !== null &&
        "message" in issue &&
        typeof issue.message === "string" &&
        "path" in issue &&
        (typeof issue.path === "string" ||
            (Array.isArray(issue.path) &&
                issue.path.every(
                    (segment: unknown) => typeof segment === "string" || typeof segment === "number",
                )))
    );
}
