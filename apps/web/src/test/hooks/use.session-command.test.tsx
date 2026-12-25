/** @vitest-environment jsdom */
// The session command wrapper that Settings and RBAC writes share: identity, refresh after commit, toasts, settle, one slot.
import { QueryClient, QueryClientProvider, QueryObserver, onlineManager } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { actAsSessionAtom, currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand } from "@/hooks/use-session-command";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

const ROOT = ["test.session"] as const;
const OTHER_ROOT = ["test.other"] as const;
const user = (id: string): AuthUser => ({
    id, email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const LOST = () => new ApiOutcomeUnknownError("network", new Error("offline"));

interface Command { name: string }
const execute = vi.fn<(command: Command, key: string) => Promise<{ id: string }>>();

function setup(accountId = "acc-a") {
    const store = createStore();
    store.set(currentUserAtom, user(accountId));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    const hook = renderHook(
        () => {
            const slot = useCommandAttemptSlot<Command, string, { panel: string }>();
            const options = (panel: string) => ({
                slot,
                target: { panel },
                ownsAttempt: (attempt: { target: { panel: string } }) => attempt.target.panel === panel,
                execute,
                postReplayCodes: [] as readonly string[],
                releaseCodes: ["IDEMPOTENCY_KEY_REUSED"] as const,
                dependents: [ROOT, OTHER_ROOT],
                successToast: (_response: { id: string }, command: Command) => ({ title: "Uji", message: `Tersimpan ${command.name}` }),
            });
            return { mine: useSessionCommand(options("mine")), other: useSessionCommand(options("other")) };
        },
        { wrapper },
    );
    return { store, qc, ...hook };
}

afterEach(() => onlineManager.setOnline(true));

describe("useSessionCommand", () => {
    it("unlocks after a server rejection and settles the slot", async () => {
        execute.mockReset().mockRejectedValueOnce(new ApiClientError(422, "Gagal", { code: "VALIDATION_ERROR" }));
        const { result } = setup();

        await act(async () => {
            await expect(result.current.mine.submit({ name: "a" })).rejects.toBeInstanceOf(ApiClientError);
        });
        expect(result.current.mine.status).toBe("failure");
        act(() => {
            expect(result.current.mine.settle()).toBe(true);
        });

        expect(result.current.other.lockedByOther).toBe(false);
    });

    it("resends the same key and payload after a lost answer and shows the success toast of the stored payload", async () => {
        execute.mockReset().mockRejectedValueOnce(LOST()).mockResolvedValueOnce({ id: "1" });
        const { result, store } = setup();

        await act(async () => { await result.current.mine.submit({ name: "a" }).catch(() => undefined); });
        expect(result.current.mine.uncertain).toBe(true);
        await act(async () => { expect((await result.current.mine.resend()).sent).toBe(true); });

        expect(execute).toHaveBeenCalledTimes(2);
        expect(execute.mock.calls[1]).toEqual(execute.mock.calls[0]);
        expect(store.get(notificationAtom)).toMatchObject({ title: "Uji", message: "Tersimpan a" });
    });

    it("sends nothing when the account changed before the resend", async () => {
        execute.mockReset().mockRejectedValueOnce(LOST());
        const { result, store } = setup();
        await act(async () => { await result.current.mine.submit({ name: "a" }).catch(() => undefined); });

        act(() => store.set(currentUserAtom, user("acc-b")));
        await act(async () => { await result.current.mine.resend().catch(() => undefined); });

        expect(execute).toHaveBeenCalledTimes(1);
    });

    it.each([
        ["429", new ApiClientError(429, "Gagal", { code: "TOO_MANY_REQUESTS" })],
        ["generic 422", new ApiClientError(422, "Gagal", { code: "VALIDATION_ERROR" })],
    ])("keeps the uncertain state after a resend rejected with %s", async (_label, rejection) => {
        execute.mockReset().mockRejectedValueOnce(LOST()).mockRejectedValueOnce(rejection);
        const { result } = setup();
        await act(async () => { await result.current.mine.submit({ name: "a" }).catch(() => undefined); });

        await act(async () => { await result.current.mine.resend().catch(() => undefined); });

        expect(result.current.mine.status).toBe("uncertain");
        expect(result.current.mine.uncertain).toBe(true);
        await act(async () => { expect((await result.current.mine.submit({ name: "b" })).sent).toBe(false); });
        expect(execute).toHaveBeenCalledTimes(2);
    });

    it("sends nothing when the account changes after a resend tapped offline, and nothing leaves when the network returns", async () => {
        execute.mockReset().mockRejectedValueOnce(LOST());
        const { result, store } = setup();
        await act(async () => { await result.current.mine.submit({ name: "a" }).catch(() => undefined); });

        onlineManager.setOnline(false);
        await act(async () => { await result.current.mine.resend().catch(() => undefined); });
        act(() => store.set(currentUserAtom, user("acc-b")));
        onlineManager.setOnline(true);
        await act(async () => { await new Promise((resolve) => setTimeout(resolve, 20)); });

        expect(execute).toHaveBeenCalledTimes(1);
    });

    it("keeps the success and shows the saved-but-stale notice when the refresh stays paused", async () => {
        execute.mockReset().mockImplementationOnce(async () => {
            onlineManager.setOnline(false);
            return { id: "1" };
        });
        const { result, qc, store } = setup();
        const queryKey = [...ROOT, "acc-a", "list"];
        const observer = new QueryObserver(qc, { queryKey, queryFn: async () => "old" });
        const unsubscribe = observer.subscribe(() => undefined);
        await waitFor(() => expect(observer.getCurrentResult().data).toBe("old"));

        await act(async () => { expect((await result.current.mine.submit({ name: "a" })).sent).toBe(true); });

        await waitFor(() => expect(result.current.mine.status).toBe("refresh-failed"));
        expect(qc.getQueryState(queryKey)?.fetchStatus).toBe("paused");
        expect(store.get(errorAtom).message).toBeFalsy();
        expect(store.get(notificationAtom)).toMatchObject({ title: "Data Belum Terbarui" });
        unsubscribe();
    });

    it("sends nothing when the act-as state changed before the resend", async () => {
        execute.mockReset().mockRejectedValueOnce(LOST());
        const { result, store } = setup();
        await act(async () => { await result.current.mine.submit({ name: "a" }).catch(() => undefined); });

        act(() => store.set(actAsSessionAtom, { target: "x" } as never));
        await act(async () => { await result.current.mine.resend().catch(() => undefined); });

        expect(execute).toHaveBeenCalledTimes(1);
    });

    it("marks every dependent root stale without a fetch after the commit", async () => {
        execute.mockReset().mockResolvedValueOnce({ id: "1" });
        const { result, qc } = setup();

        await act(async () => { await result.current.mine.submit({ name: "a" }); });

        for (const queryKey of [ROOT, OTHER_ROOT]) {
            expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey, type: "all", refetchType: "none" });
        }
    });

    it("keeps the success and shows the saved-but-stale notice when the refresh of an active read fails", async () => {
        execute.mockReset().mockResolvedValueOnce({ id: "1" });
        const { result, qc, store } = setup();
        let fail = false;
        const observer = new QueryObserver(qc, {
            queryKey: [...ROOT, "acc-a", "list"],
            queryFn: async () => {
                if (fail) throw new Error("read failed");
                return "old";
            },
        });
        const unsubscribe = observer.subscribe(() => undefined);
        await waitFor(() => expect(observer.getCurrentResult().data).toBe("old"));
        fail = true;

        await act(async () => { expect((await result.current.mine.submit({ name: "a" })).sent).toBe(true); });

        await waitFor(() => expect(result.current.mine.status).toBe("refresh-failed"));
        expect(store.get(errorAtom).message).toBeFalsy();
        expect(store.get(notificationAtom)).toMatchObject({
            title: "Data Belum Terbarui",
            message: "Tersimpan, tetapi data terbaru gagal dimuat. Muat ulang halaman.",
        });
        unsubscribe();
    });

    it("locks the hook of another target while one attempt waits, and sends nothing for it", async () => {
        execute.mockReset().mockRejectedValueOnce(LOST());
        const { result } = setup();
        await act(async () => { await result.current.mine.submit({ name: "a" }).catch(() => undefined); });

        expect(result.current.other.lockedByOther).toBe(true);
        expect(result.current.mine.lockedByOther).toBe(false);
        await act(async () => { expect((await result.current.other.submit({ name: "b" })).sent).toBe(false); });
        expect(execute).toHaveBeenCalledTimes(1);
    });

    it("tells Periksa Data apart: it reads the data and keeps the attempt", async () => {
        execute.mockReset().mockRejectedValueOnce(LOST());
        const { result, store } = setup();
        await act(async () => { await result.current.mine.submit({ name: "a" }).catch(() => undefined); });

        await act(async () => { await result.current.mine.periksaData(); });

        expect(store.get(notificationAtom)).toMatchObject({
            title: "Periksa Data",
            message: "Data terbaru dimuat. Periksa hasilnya sebelum Kirim Ulang.",
        });
        expect(result.current.mine.uncertain).toBe(true);
    });
});
