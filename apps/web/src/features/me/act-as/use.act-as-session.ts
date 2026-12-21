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
    actAsEndedAtom,
    actAsResumeDoneAtom,
    actAsSessionAtom,
    beginActAsAtom,
    currentUserAtom,
    endActAsAtom,
    isActAsAtom,
} from "@/features/auth/auth.store";
import { notificationAtom } from "@/shared/store";
import type { ResponseActAsOpenDTO } from "./act-as.schema";
import * as actAsService from "./act-as.service";
import { useActAsStatus, useActionActAs } from "./use.act-as";

/**
 * Session actions for the components (confirm dialog, banner). The act-as token lives on the BFF, in the Redis
 * session (ADR 0033 §3); the tab keeps only the session facts. These actions move them in and out (ui.md → Session behavior).
 */
export function useActAsSession() {
    const store = useStore();
    const qc = useQueryClient();
    const navigate = useNavigate();
    const { start: startMutation, resume: resumeMutation, end: endMutation } = useActionActAs();
    const session = useAtomValue(actAsSessionAtom);
    const isActAs = useAtomValue(isActAsAtom);

    // Read the target's user (the BFF sends the act-as token it holds, BR6), then switch the web app to it.
    // `generation` is read before the request. A logout or an end since then makes the response stale.
    const begin = async (response: ResponseActAsOpenDTO, generation: number): Promise<boolean> => {
        if (store.get(actAsGenerationAtom) !== generation) return discardStale();
        try {
            // Every act-as session reads its target again: a cached answer of an earlier session may be old.
            const me = await qc.query({ ...authQueries.me(response.target.id), staleTime: 0 });
            if (store.get(actAsGenerationAtom) !== generation) return discardStale();
            // The target list answers 403 ACT_AS_BLOCKED during act-as (own token only). Drop it before the switch.
            qc.removeQueries({ queryKey: [ACT_AS_KEY, "targets"] });
            store.set(beginActAsAtom, {
                user: me.account,
                session: { target: response.target, started_at: response.started_at, expires_at: response.expires_at },
            });
        } catch (error) {
            // The server session is open but the web app cannot use it: close it, then show the original error.
            await actAsService.endSession().catch(() => undefined);
            throw error;
        }
        // Cached data belongs to the other identity.
        void qc.resetQueries();
        return true;
    };

    // The new server session is not wanted: close it (best effort) and install nothing.
    const discardStale = async (): Promise<false> => {
        await actAsService.endSession().catch(() => undefined);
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

    // The tab drops the session facts at once. The BFF ends the API session with the token it holds and rotates the
    // session ID (BR11 end entry, AC14).
    const end = async (): Promise<void> => {
        if (!store.get(isActAsAtom)) return;
        store.set(endActAsAtom);
        try {
            await endMutation.mutateAsync();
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
        const timer = setTimeout(() => void end(), Math.max(0, new Date(session.expires_at).getTime() - Date.now()));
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
