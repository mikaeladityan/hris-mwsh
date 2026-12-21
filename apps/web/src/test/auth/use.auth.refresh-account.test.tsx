/** @vitest-environment jsdom */
// FS01/FS02, s04-F1: the REFRESH-TOKEN cookie is shared by all tabs. A refresh answer for another account than the one
// this tab is signed in as must never be applied, replayed, or kept: the tab ends its session and goes to login.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const navigateMock = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigateMock,
}));

import { apiFetch } from "@/lib/api";
import { jotaiStore } from "@/lib/store";
import { registerAuthBridge } from "@/features/auth/auth.bridge";
import { resolveAuthToken } from "@/features/auth/auth.guard";
import * as authService from "@/features/auth/auth.service";
import { useActionAuth } from "@/features/auth/use.auth";
import {
  accessTokenAtom,
  beginActAsAtom,
  clearSessionAtom,
  currentUserAtom,
} from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

const userOf = (id: string): AuthUser => ({
  id,
  email: `${id}@example.test`,
  status: "ACTIVE",
  role: "manager",
  permissions: ["x:y:z"],
  profile: { first_name: id, last_name: null, photo: null },
});
const answerFor = (accountId: string, accessToken: string) => ({
  accountId,
  accessToken,
  refreshToken: "r",
  accessTokenExpiresIn: 60,
  refreshTokenExpiresIn: 600,
});
const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

let assign: ReturnType<typeof vi.fn>;

beforeEach(() => {
  registerAuthBridge();
  assign = vi.fn();
  vi.stubGlobal("location", { ...window.location, assign });
  jotaiStore.set(clearSessionAtom);
});
afterEach(() => {
  jotaiStore.set(clearSessionAtom);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  navigateMock.mockClear();
});

describe("request bridge: refresh answer of another account", () => {
  it("applies no token, replays no request, clears the session and goes to login", async () => {
    jotaiStore.set(currentUserAtom, userOf("A"));
    jotaiStore.set(accessTokenAtom, "TOKEN-A");
    const refresh = vi.spyOn(authService, "refresh").mockResolvedValue(answerFor("B", "TOKEN-B"));
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(json(401, { message: "expired" }));

    await expect(apiFetch("/api/app/anything")).rejects.toBeDefined();

    expect(refresh).toHaveBeenCalledTimes(1);
    // Exact call list: only the first request. No replay with the token of B.
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(jotaiStore.get(accessTokenAtom)).toBeNull();
    expect(jotaiStore.get(currentUserAtom)).toBeNull();
    // A full page load to the login page drops every in-memory cache of account A.
    expect(assign).toHaveBeenCalledTimes(1);
    expect(assign).toHaveBeenCalledWith("/login?notice=account_changed");
  });

  it("same account: the token is applied and the request is replayed once", async () => {
    jotaiStore.set(currentUserAtom, userOf("A"));
    jotaiStore.set(accessTokenAtom, "TOKEN-A");
    vi.spyOn(authService, "refresh").mockResolvedValue(answerFor("A", "TOKEN-A2"));
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(json(401, { message: "expired" }))
      .mockResolvedValueOnce(json(200, { status: "success", data: { ok: true } }));

    await expect(apiFetch("/api/app/anything")).resolves.toEqual({ ok: true });

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(jotaiStore.get(accessTokenAtom)).toBe("TOKEN-A2");
    expect(jotaiStore.get(currentUserAtom)?.id).toBe("A");
    expect(assign).not.toHaveBeenCalled();
  });
});

describe("bootstrap guard: refresh answer of another account", () => {
  it("applies no token, clears the session and answers null", async () => {
    const store = createStore();
    store.set(currentUserAtom, userOf("A"));
    vi.spyOn(authService, "refresh").mockResolvedValue(answerFor("B", "TOKEN-B"));

    expect(await resolveAuthToken(store as never)).toBeNull();

    expect(store.get(accessTokenAtom)).toBeNull();
    expect(store.get(currentUserAtom)).toBeNull();
    expect(assign).toHaveBeenCalledWith("/login?notice=account_changed");
  });

  it("no signed-in account yet (first bootstrap after a reload): accepts the answer", async () => {
    const store = createStore();
    vi.spyOn(authService, "refresh").mockResolvedValue(answerFor("B", "TOKEN-B"));

    expect(await resolveAuthToken(store as never)).toBe("TOKEN-B");

    expect(store.get(accessTokenAtom)).toBe("TOKEN-B");
    expect(assign).not.toHaveBeenCalled();
  });

  it("same account: accepts the answer", async () => {
    const store = createStore();
    store.set(currentUserAtom, userOf("A"));
    vi.spyOn(authService, "refresh").mockResolvedValue(answerFor("A", "TOKEN-A2"));

    expect(await resolveAuthToken(store as never)).toBe("TOKEN-A2");
    expect(assign).not.toHaveBeenCalled();
  });
});

describe("refresh action: refresh answer of another account", () => {
  const setup = () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={qc}>
        <JotaiProvider store={jotaiStore}>{children}</JotaiProvider>
      </QueryClientProvider>
    );
    return renderHook(() => useActionAuth(), { wrapper });
  };

  it("applies no token and clears the session", async () => {
    jotaiStore.set(currentUserAtom, userOf("A"));
    jotaiStore.set(accessTokenAtom, "TOKEN-A");
    vi.spyOn(authService, "refresh").mockResolvedValue(answerFor("B", "TOKEN-B"));
    const { result } = setup();

    await act(async () => {
      await result.current.refresh.mutateAsync().catch(() => undefined);
    });

    expect(jotaiStore.get(accessTokenAtom)).toBeNull();
    expect(jotaiStore.get(currentUserAtom)).toBeNull();
    await waitFor(() => expect(assign).toHaveBeenCalledWith("/login?notice=account_changed"));
  });

  it("act-as: compares with the own user, not with the target", async () => {
    jotaiStore.set(currentUserAtom, userOf("A"));
    jotaiStore.set(accessTokenAtom, "TOKEN-A");
    jotaiStore.set(beginActAsAtom, {
      user: userOf("TARGET"),
      token: "ACT",
      session: { target: { id: "TARGET", email: "t@example.test", name: "T" }, started_at: new Date(), expires_at: new Date() },
    });
    vi.spyOn(authService, "refresh").mockResolvedValue(answerFor("A", "TOKEN-A2"));
    const { result } = setup();

    await act(async () => {
      await result.current.refresh.mutateAsync();
    });

    expect(jotaiStore.get(accessTokenAtom)).toBe("TOKEN-A2");
    expect(assign).not.toHaveBeenCalled();
  });
});
