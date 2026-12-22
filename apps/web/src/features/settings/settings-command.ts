import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import {
    useSessionCommand,
    type SessionCommandAttempt,
    type SessionCommandSlot,
} from "@/hooks/use-session-command";
import { ApiOutcomeUnknownError } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { SETTINGS_KEY_RELEASE_CODES } from "./settings-keys";

/** The attempt slot of a Settings write form: the page that stays mounted owns it (FS12). */
export type SettingsSlot<TPayload, TTarget> = SessionCommandSlot<TPayload, TTarget>;
export type SettingsAttempt<TPayload, TTarget> = SessionCommandAttempt<TPayload, TTarget>;

export function useSettingsAttemptSlot<TPayload, TTarget>(): SettingsSlot<TPayload, TTarget> {
    return useCommandAttemptSlot<TPayload, string, TTarget>();
}

export const SESSION_CHANGED_MESSAGE = "Sesi berubah sebelum data dikirim. Muat ulang halaman, lalu coba lagi.";

/**
 * What a rejected write call means for the form: `failure` is a confirmed answer the form shows (the caller then calls
 * `settle`); `identity` stopped the send; `uncertain` shows the uncertain state of the hook and needs no message.
 */
export function writeAnswer(error: unknown): "failure" | "identity" | "uncertain" {
    if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return "identity";
    return classifyMutationOutcome(error);
}

interface Options<TPayload, TResponse, TTarget> {
    slot: SettingsSlot<TPayload, TTarget>;
    /** What a new attempt of this hook is for. The slot stores it with the attempt. */
    target: TTarget;
    ownsAttempt?: (attempt: SettingsAttempt<TPayload, TTarget>) => boolean;
    execute: (payload: TPayload, idempotencyKey: string) => Promise<TResponse>;
    /** The codes a resend answer can carry only when the server ran the command check after its replay check. */
    postReplayCodes: readonly string[];
    /** Query roots that the saved change makes stale. */
    dependents: readonly (readonly string[])[];
    /** The toast of a confirmed save. */
    successToast: (response: TResponse, payload: TPayload) => { title: string; message: string };
}

/** The write hook of every Settings form: the shared session command with the Settings key release codes. */
export function useSettingsCommand<TPayload, TResponse, TTarget>(options: Options<TPayload, TResponse, TTarget>) {
    return useSessionCommand<TPayload, TResponse, TTarget>({ ...options, releaseCodes: SETTINGS_KEY_RELEASE_CODES });
}
