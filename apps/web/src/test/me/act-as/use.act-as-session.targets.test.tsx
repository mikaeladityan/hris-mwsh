/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const env = vi.hoisted(() => ({
    readToken: (): string | null => null,
    calls: [] as Array<[string, string | null]>,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => vi.fn(),
}));
// Like the real apiFetch, the mock reads the token when the request is sent, not when the query was created.
vi.mock("@/lib/api", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/lib/api")>()),
    apiFetch: vi.fn(async (path: string, options?: { method?: string }) => {
        env.calls.push([`${options?.method ?? "GET"} ${path}`, env.readToken()]);
        if (path === "/me/act-as/targets") return { items: [], total: 0, page: 1, take: 20, query: { page: 1, take: 20 } };
        if (path === "/me/act-as/session" && options?.method === "POST") {
            return {
                tokens: { accessToken: "ACT-TOKEN", accessTokenExpiresIn: 3600 },
                started_at: "2026-11-17T09:00:00.000Z",
                expires_at: "2026-11-17T10:00:00.000Z",
                target: { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari" },
            };
        }
        return { ended: true };
    }),
}));

import * as authService from "@/features/auth/auth.service";
import { accessTokenAtom, currentUserAtom, effectiveTokenAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { useActAsTargets } from "@/features/me/act-as/use.act-as";
import { useActAsSession } from "@/features/me/act-as/use.act-as-session";

const OWN_USER: AuthUser = {
    id: "own", email: "budi@example.test", status: "ACTIVE", role: "manager", permissions: [],
    profile: { first_name: "Budi", last_name: null, photo: null },
};

afterEach(() => {
    env.calls.length = 0;
    vi.restoreAllMocks();
});

describe("start while the target view is mounted (QA Q2)", () => {
    it("sends no targets request with the act-as token: the list is dropped before the token switch", async () => {
        const store = createStore();
        store.set(accessTokenAtom, "OWN-TOKEN");
        store.set(currentUserAtom, OWN_USER);
        env.readToken = () => store.get(effectiveTokenAtom);
        vi.spyOn(authService, "meWithActAsToken").mockResolvedValue({ account: { ...OWN_USER, id: "t1", created_at: "x" } });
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

        // No request carries the act-as token. The mounted list may re-request once with the own token while it is dropped.
        expect(env.calls.filter(([, token]) => token !== "OWN-TOKEN")).toEqual([]);
        expect(env.calls.slice(0, 2)).toEqual([
            ["GET /me/act-as/targets", "OWN-TOKEN"],
            ["POST /me/act-as/session", "OWN-TOKEN"],
        ]);
        expect(env.calls.slice(2).every(([call]) => call === "GET /me/act-as/targets")).toBe(true);
    });
});
