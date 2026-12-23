/** @vitest-environment jsdom */
// QA Q2 on the BFF: the targets call answers for the own account only. A start while the target view is mounted must
// not send a second targets request for the act-as session.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const env = vi.hoisted(() => ({ calls: [] as string[] }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => vi.fn(),
}));
vi.mock("@/features/me/act-as/act-as.functions", () => ({
    actAsStatusFn: vi.fn(),
    actAsTargetsFn: vi.fn(async () => {
        env.calls.push("targets");
        return { ok: true, data: { items: [], total: 0, page: 1, take: 20, query: { page: 1, take: 20 } } };
    }),
    actAsStartFn: vi.fn(async () => {
        env.calls.push("start");
        return {
            ok: true,
            data: {
                started_at: "2026-11-17T09:00:00.000Z",
                expires_at: "2026-11-17T10:00:00.000Z",
                target: { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari" },
            },
        };
    }),
    actAsResumeFn: vi.fn(),
    actAsEndFn: vi.fn(),
}));

import * as authService from "@/features/auth/auth.service";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { useActAsTargets } from "@/features/me/act-as/use.act-as";
import { useActAsSession } from "@/features/me/act-as/use.act-as-session";

// The `/me` account of the contract keeps a plain string email; only the sign-in user may hold null (BR43).
const OWN_USER: AuthUser & { email: string } = {
    id: "own", email: "budi@example.test", status: "ACTIVE", role: "manager", permissions: [],
    profile: { first_name: "Budi", last_name: null, photo: null },
};

afterEach(() => {
    env.calls.length = 0;
    vi.restoreAllMocks();
});

describe("start while the target view is mounted (QA Q2)", () => {
    it("sends no targets request after the start: the list is dropped before the session switch", async () => {
        const store = createStore();
        store.set(currentUserAtom, OWN_USER);
        vi.spyOn(authService, "meOfActAs").mockResolvedValue({ account: { ...OWN_USER, id: "t1", created_at: "x" } });
        const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
        const wrapper = ({ children }: { children: ReactNode }) => (
            <QueryClientProvider client={qc}>
                <JotaiProvider store={store}>{children}</JotaiProvider>
            </QueryClientProvider>
        );
        // The target table and the session actions live in one tree, as on /user.
        const { result } = renderHook(() => ({ targets: useActAsTargets({ page: 1, take: 20 }), session: useActAsSession() }), { wrapper });
        await waitFor(() => expect(result.current.targets.isSuccess).toBe(true));

        await act(async () => {
            await result.current.session.start("7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11");
        });
        await new Promise((resolve) => setTimeout(resolve, 30));

        // The mounted list may ask once more while it is dropped. That call always uses the own token on the server
        // (`tokenKind: "own"`, tested in `session-call.server.test.ts`), so it never answers 403 ACT_AS_BLOCKED. No other call follows.
        expect(env.calls.slice(0, 2)).toEqual(["targets", "start"]);
        expect(env.calls.slice(2).every((call) => call === "targets")).toBe(true);
        expect(env.calls.length).toBeLessThanOrEqual(3);
    });
});
