import { useCallback } from "react";
import { useQueryClient, type QueryClient, type QueryKey } from "@tanstack/react-query";
import { useSetAtom, useStore } from "jotai";
import { actAsSessionAtom, currentUserAtom } from "@/features/auth/auth.store";
import { useCommandAttemptSlot, type CommandAttemptSlot, type CommandSlotAttempt } from "@/hooks/use-command-attempt-slot";
import { useCommandOutcome } from "@/hooks/use-command-outcome";
import { ApiOutcomeUnknownError } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { notificationAtom } from "@/shared/store";
import { SETTINGS_KEY_RELEASE_CODES } from "./settings-keys";

/** The identity of a Settings write is the account and the act-as state of the BFF session (FS12). */
type SettingsIdentity = string;

/** The attempt slot of a Settings write form: the page that stays mounted owns it (FS12). */
export type SettingsSlot<TPayload, TTarget> = CommandAttemptSlot<TPayload, SettingsIdentity, TTarget>;
export type SettingsAttempt<TPayload, TTarget> = CommandSlotAttempt<TPayload, SettingsIdentity, TTarget>;

export function useSettingsAttemptSlot<TPayload, TTarget>(): SettingsSlot<TPayload, TTarget> {
    return useCommandAttemptSlot<TPayload, SettingsIdentity, TTarget>();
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

export const STALE_AFTER_SAVE_MESSAGE = "Tersimpan, tetapi data terbaru gagal dimuat. Muat ulang halaman.";

type KeyRoots = readonly (readonly string[])[];

/** The exact keys of the cached reads under the roots that are on screen now: the reads a save must refresh. */
function activeKeys(qc: QueryClient, roots: KeyRoots): QueryKey[] {
    return roots.flatMap((queryKey) => qc.getQueryCache().findAll({ queryKey, type: "active" }).map((query) => query.queryKey));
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
    dependents: KeyRoots;
    /** The toast of a confirmed save. */
    successToast: (response: TResponse, payload: TPayload) => { title: string; message: string };
}

/**
 * The write hook of every Settings form: the shared outcome layer with the settings identity, key release codes, and
 * refresh rules. The refresh runs after the commit and never changes the outcome (FS12).
 */
export function useSettingsCommand<TPayload, TResponse, TTarget>(options: Options<TPayload, TResponse, TTarget>) {
    const qc = useQueryClient();
    const store = useStore();
    const setNotif = useSetAtom(notificationAtom);
    const { slot } = options;

    const outcome = useCommandOutcome<TPayload, TResponse, SettingsIdentity, TTarget>({
        slot,
        target: options.target,
        ownsAttempt: options.ownsAttempt,
        execute: (payload, key) => options.execute(payload, key),
        readIdentity: () => `${store.get(currentUserAtom)?.id ?? ""}|${store.get(actAsSessionAtom) ? "act-as" : "own"}`,
        postReplayCodes: options.postReplayCodes,
        releaseCodes: SETTINGS_KEY_RELEASE_CODES,
        // The refresh below is the status of the save. Invalidation without a fetch marks every cached read stale.
        onCommit: () => options.dependents.forEach((queryKey) => void qc.invalidateQueries({ queryKey, type: "all", refetchType: "none" })),
        refreshQueryKeys: () => activeKeys(qc, options.dependents),
        onRefreshResult: (fresh) => {
            if (!fresh) setNotif({ title: "Data Belum Terbarui", message: STALE_AFTER_SAVE_MESSAGE });
        },
    });

    const submit = async (payload: TPayload) => {
        const result = await outcome.submit(payload);
        if (result.sent) setNotif(options.successToast(result.response, payload));
        return result;
    };

    const resend = async () => {
        const payload = slot.get()?.payload;
        const result = await outcome.resend();
        if (result.sent && payload !== undefined) setNotif(options.successToast(result.response, payload));
        return result;
    };

    // The caller has shown a rejection: let the slot go when the rejection is a confirmed failure.
    const settle = useCallback((): boolean => {
        const held = slot.get();
        return held !== null && outcome.acknowledge(held.key);
    }, [outcome.acknowledge, slot.get]);

    // "Periksa Data": read the data again, then tell whether it worked. It never changes the attempt.
    const periksaData = async (): Promise<void> => {
        const fresh = await outcome.checkData();
        setNotif({
            title: "Periksa Data",
            message: fresh ? "Data terbaru dimuat. Periksa hasilnya sebelum Kirim Ulang." : "Data terbaru gagal dimuat. Coba lagi.",
        });
    };

    const uncertain = outcome.status === "uncertain" || outcome.resending;
    return {
        ...outcome,
        submit,
        resend,
        settle,
        periksaData,
        /** The form is read-only and shows "Kirim Ulang". */
        uncertain,
        /** Another form holds the slot, so this form cannot send. */
        lockedByOther: slot.attempt !== null && outcome.attempt === null,
    };
}
