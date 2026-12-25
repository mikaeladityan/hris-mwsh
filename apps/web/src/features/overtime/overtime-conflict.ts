// The 409 answers of the HR overtime writes (overtime api.md → Error cases). A conflict shows the standard text of ui.md → States
// and makes the screen load the record again. The write keeps its attempt rules: only the message of the error changes (FS12).
import type { SubmitWrite } from "@/hooks/use-submit-flow";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { holidayRowNeedsReload } from "./overtime.queries";

export const VERIFY_CONFLICT_MESSAGE = "Realisasi sudah diverifikasi. Muat ulang halaman.";
export const HOLIDAY_STALE_MESSAGE = "Usulan kredit sudah berubah. Data dimuat ulang.";
export const HOLIDAY_PENDING_MESSAGE = "Menunggu realisasi perintah lain.";
export const HOLIDAY_CREDIT_FAILED_MESSAGE = "Kredit cuti gagal. Coba lagi.";

const isConflict = (error: unknown, code: string): error is ApiClientError =>
    error instanceof ApiClientError && error.status === 409 && apiErrorCode(error) === code;

const withMessage = (error: ApiClientError, message: string) => new ApiClientError(error.status, message, error.body);

/** A verification on a revision that is no longer current answers 409 `STALE_VERSION`: the screen loads the realization again. */
export const verifyConflictNeedsReload = (error: unknown): boolean => isConflict(error, "STALE_VERSION");

export function verifyConflict(error: unknown): unknown {
    return verifyConflictNeedsReload(error) ? withMessage(error as ApiClientError, VERIFY_CONFLICT_MESSAGE) : error;
}

/** `STALE_PROPOSAL` and `REALIZATION_PENDING` reload the list row (`holidayRowNeedsReload`); `CREDIT_FAILED` keeps the record. */
export function holidayConflict(error: unknown): unknown {
    if (isConflict(error, "STALE_PROPOSAL")) return withMessage(error, HOLIDAY_STALE_MESSAGE);
    if (isConflict(error, "REALIZATION_PENDING")) return withMessage(error, HOLIDAY_PENDING_MESSAGE);
    if (isConflict(error, "CREDIT_FAILED")) return withMessage(error, HOLIDAY_CREDIT_FAILED_MESSAGE);
    return error;
}

export const holidayConflictNeedsReload = (error: unknown): boolean => holidayRowNeedsReload(error);

/** Wraps a session command write: a rejected `submit` or `resend` goes through `remap`, and `reload` runs when `needsReload` says so. */
export function guardWrite<TCommand, TResponse>(
    write: SubmitWrite<TCommand, TResponse>,
    rules: { remap: (error: unknown) => unknown; needsReload: (error: unknown) => boolean; reload: () => void },
): SubmitWrite<TCommand, TResponse> {
    const guard = async (send: () => ReturnType<typeof write.resend>) => {
        try {
            return await send();
        } catch (error) {
            if (rules.needsReload(error)) rules.reload();
            throw rules.remap(error);
        }
    };
    return { ...write, submit: (command) => guard(() => write.submit(command)), resend: () => guard(write.resend) };
}
