import { useEffect } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useAtomValue, useSetAtom, useStore } from "jotai";
import { ACT_AS_KEY } from "./act-as.queries";
import { authQueries } from "@/features/auth/auth.queries";
import { refreshMeFeatures } from "@/features/auth/auth.shell";
import {
    actAsCanStartAtom,
    actAsGenerationAtom,
    actAsTokenAtom,
    actAsEndedAtom,
    actAsResumeDoneAtom,
    actAsSessionAtom,
    beginActAsAtom,
    currentUserAtom,
    endActAsAtom,
    isActAsAtom,
} from "@/features/auth/auth.store";
import { notificationAtom } from "@/shared/store";
import type { ResponseActAsSessionDTO } from "@hris/shared/me/act-as/act-as.schema";
import * as actAsService from "./act-as.service";
import { useActAsStatus, useActionActAs } from "./use.act-as";

/**
 * Session actions for the components (confirm dialog, banner). The act-as token lives in the auth
 * store (memory only, ADR 0007); these actions move it in and out (ui.md → Session behavior).
 */
export function useActAsSession() {
    const store = useStore();
    const qc = useQueryClient();
    const navigate = useNavigate();
    const { start: startMutation, resume: resumeMutation, end: endMutation } = useActionActAs();
    const session = useAtomValue(actAsSessionAtom);
    const isActAs = useAtomValue(isActAsAtom);

    // Read the target's user with the act-as token (BR6), then switch the web app to it.
    // `generation` is read before the request. A logout or an end since then makes the response stale.
    const begin = async (response: ResponseActAsSessionDTO, generation: number): Promise<boolean> => {
        const token = response.tokens.accessToken;
        if (store.get(actAsGenerationAtom) !== generation) return discardStale(token);
        try {
            const me = await qc.query(authQueries.me(token));
            if (store.get(actAsGenerationAtom) !== generation) return discardStale(token);
            // The target list answers 403 with an act-as token (own token only). Drop it BEFORE the token switch:
            // a mounted observer would refetch with the queryFn of its last render, and apiFetch reads the token at send time.
            qc.removeQueries({ queryKey: [ACT_AS_KEY, "targets"] });
            store.set(beginActAsAtom, {
                user: me.account,
                token,
                session: { target: response.target, started_at: response.started_at, expires_at: response.expires_at },
            });
        } catch (error) {
            // The server session is open but the web app cannot use it: close it, then show the original error.
            await actAsService.endSession(token).catch(() => undefined);
            throw error;
        }
        // Cached data belongs to the other identity.
        void qc.resetQueries();
        return true;
    };

    // The new server session is not wanted: close it with its own token (best effort) and install nothing.
    const discardStale = async (token: string): Promise<false> => {
        await actAsService.endSession(token).catch(() => undefined);
        return false;
    };

    const start = async (targetAccountId: string): Promise<void> => {
        const generation = store.get(actAsGenerationAtom);
        const response = await startMutation.mutateAsync({ target_account_id: targetAccountId });
        if (await begin(response, generation)) void navigate({ to: "/" });
    };

    const resume = async (): Promise<void> => {
        const generation = store.get(actAsGenerationAtom);
        await begin(await resumeMutation.mutateAsync(), generation);
    };

    // The DELETE carries the act-as token of the session it ends, captured before the token is dropped
    // (BR11 end entry; the server ends only that `sid`).
    const end = async (): Promise<void> => {
        const token = store.get(actAsTokenAtom);
        if (!token) return;
        store.set(endActAsAtom);
        try {
            await endMutation.mutateAsync(token);
        } catch {
            // The session key expires by itself (ADR 0007); the web app is already back on the own session.
        }
    };

    return { session, isActAs, start, resume, end };
}

/**
 * Mount once in the app shell. It resumes an active session after a reload (Q19), ends the session
 * at `expires_at` (AC20), and clears the cache and notifies after every end, including a 401.
 */
export function useActAsLifecycle(): void {
    const store = useStore();
    const qc = useQueryClient();
    const navigate = useNavigate();
    const setNotif = useSetAtom(notificationAtom);
    const user = useAtomValue(currentUserAtom);
    const { session, isActAs, resume, end } = useActAsSession();
    const resumeDone = useAtomValue(actAsResumeDoneAtom);
    const ended = useAtomValue(actAsEndedAtom);
    const status = useActAsStatus(!!user && !isActAs);

    // The sidebar and the `/user` guard read can_start from the store. It is false during act-as (BR13, UX only).
    useEffect(() => {
        if (isActAs) store.set(actAsCanStartAtom, false);
        else if (status.data) store.set(actAsCanStartAtom, status.data.can_start);
    }, [status.data, isActAs]);

    // Resume: only once per page load, so an end never starts a session again.
    useEffect(() => {
        if (!status.data || resumeDone || isActAs) return;
        store.set(actAsResumeDoneAtom, true);
        if (status.data.session) void resume().catch(() => undefined);
    }, [status.data, resumeDone, isActAs]);

    useEffect(() => {
        if (!session) return;
        const timer = setTimeout(() => void end(), Math.max(0, session.expires_at.getTime() - Date.now()));
        return () => clearTimeout(timer);
    }, [session]);

    useEffect(() => {
        if (!ended) return;
        store.set(actAsEndedAtom, null);
        void qc.resetQueries();
        // The own user comes back with a false RM Issuance flag; /me with the own token brings the real one (BR5, N6).
        void refreshMeFeatures(store, qc).catch(() => undefined);
        setNotif({ title: "Act-as", message: "Sesi act-as berakhir" });
        void navigate({ to: "/user" });
    }, [ended]);
}
