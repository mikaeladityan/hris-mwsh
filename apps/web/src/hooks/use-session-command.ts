import { useCallback } from "react";
import { useQueryClient, type QueryClient, type QueryKey } from "@tanstack/react-query";
import { useSetAtom, useStore } from "jotai";
import { actAsSessionAtom, currentUserAtom } from "@/features/auth/auth.store";
import type { CommandAttemptSlot, CommandSlotAttempt } from "@/hooks/use-command-attempt-slot";
import { useCommandOutcome } from "@/hooks/use-command-outcome";
import { notificationAtom } from "@/shared/store";

/** The identity of a session command is the account and the act-as state of the BFF session (FS12). */
export type SessionCommandIdentity = string;
export type SessionCommandSlot<TPayload, TTarget> = CommandAttemptSlot<TPayload, SessionCommandIdentity, TTarget>;
export type SessionCommandAttempt<TPayload, TTarget> = CommandSlotAttempt<TPayload, SessionCommandIdentity, TTarget>;

export const STALE_AFTER_SAVE_MESSAGE = "Tersimpan, tetapi data terbaru gagal dimuat. Muat ulang halaman.";

type KeyRoots = readonly (readonly string[])[];

/** The exact keys of the cached reads under the roots that are on screen now: the reads a save must refresh. */
function activeKeys(qc: QueryClient, roots: KeyRoots): QueryKey[] {
    return roots.flatMap((queryKey) => qc.getQueryCache().findAll({ queryKey, type: "active" }).map((query) => query.queryKey));
}

interface Options<TPayload, TResponse, TTarget> {
    slot: SessionCommandSlot<TPayload, TTarget>;
    /** What a new attempt of this hook is for. The slot stores it with the attempt. */
    target: TTarget;
    ownsAttempt?: (attempt: SessionCommandAttempt<TPayload, TTarget>) => boolean;
    execute: (payload: TPayload, idempotencyKey: string) => Promise<TResponse>;
    /** The codes a resend answer can carry only when the server ran the command check after its replay check. */
    postReplayCodes: readonly string[];
    /** The codes of a 409 that release the idempotency key (the key met another body). */
    releaseCodes: readonly string[];
    /** Explicit: the key follows this identity of the payload, not the whole payload (see `useCommandKey`). Attendance punch only. */
    keyIdentity?: (payload: TPayload) => unknown;
    /** Query roots that the saved change makes stale. */
    dependents: KeyRoots;
    /** The toast of a confirmed save. */
    successToast: (response: TResponse, payload: TPayload) => { title: string; message: string };
}

/**
 * The write hook of a form that sends a command in the BFF session: the shared outcome layer with the session
 * identity, the refresh rules, and the toasts. A feature passes its key roots, codes, request, and toast text.
 * The refresh runs after the commit and never changes the outcome (FS12).
 */
export function useSessionCommand<TPayload, TResponse, TTarget>(options: Options<TPayload, TResponse, TTarget>) {
    const qc = useQueryClient();
    const store = useStore();
    const setNotif = useSetAtom(notificationAtom);
    const { slot } = options;

    const outcome = useCommandOutcome<TPayload, TResponse, SessionCommandIdentity, TTarget>({
        slot,
        target: options.target,
        ownsAttempt: options.ownsAttempt,
        execute: (payload, key) => options.execute(payload, key),
        readIdentity: () => `${store.get(currentUserAtom)?.id ?? ""}|${store.get(actAsSessionAtom) ? "act-as" : "own"}`,
        postReplayCodes: options.postReplayCodes,
        releaseCodes: options.releaseCodes,
        keyIdentity: options.keyIdentity,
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
