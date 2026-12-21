/** @vitest-environment jsdom */
// Logout during act-as through the real transport: the own token is expired, so any call made with it answers 401 and
// would ask for a refresh. That refresh would queue behind the logout's own queue entry and deadlock it.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const navigateMock = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigateMock,
}));

import { jotaiStore } from "@/lib/store";
import { registerAuthBridge } from "@/features/auth/auth.bridge";
import * as authService from "@/features/auth/auth.service";
import { useActionAuth } from "@/features/auth/use.auth";
import { accessTokenAtom, actAsTokenAtom, beginActAsAtom, clearSessionAtom, currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

const OWN: AuthUser = {
  id: "own",
  email: "own@example.test",
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: "O", last_name: null, photo: null },
};

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  registerAuthBridge();
  jotaiStore.set(accessTokenAtom, "EXPIRED-OWN-TOKEN");
  jotaiStore.set(currentUserAtom, OWN);
  jotaiStore.set(beginActAsAtom, {
    user: { ...OWN, id: "target" },
    token: "ACT-TOKEN",
    session: { target: { id: "target", email: "t@example.test", name: "T" }, started_at: new Date(), expires_at: new Date() },
  });
});
afterEach(() => {
  jotaiStore.set(clearSessionAtom);
  vi.restoreAllMocks();
  navigateMock.mockClear();
});

describe("logout during act-as with an expired own token", () => {
  it("ends the act-as session with the explicit act-as token, never asks for a refresh, and does not deadlock the queue", async () => {
    const refresh = vi.spyOn(authService, "refresh").mockResolvedValue({ accountId: "own", accessToken: "X", refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 });
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (_url, init) => {
      const header = (init?.headers as Record<string, string> | undefined)?.Authorization;
      return header === "Bearer ACT-TOKEN" ? json(200, { status: "success", data: { ended: true } }) : json(401, { message: "expired" });
    });
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={qc}><JotaiProvider store={jotaiStore}>{children}</JotaiProvider></QueryClientProvider>
    );
    const { result } = renderHook(() => useActionAuth(), { wrapper });
    act(() => { result.current.logout.mutate(); });

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true), { timeout: 2000 });
    expect(refresh).not.toHaveBeenCalled();
    expect(logout).toHaveBeenCalledTimes(1);
    // One call to the act-as end route, carrying the act-as token as its explicit Authorization.
    expect(fetchMock.mock.calls.map(([url, init]) => [new URL(String(url), "http://_").pathname, (init as RequestInit).method, ((init as RequestInit).headers as Record<string, string>).Authorization])).toEqual([
      ["/api/app/me/act-as/session", "DELETE", "Bearer ACT-TOKEN"],
    ]);
    expect(jotaiStore.get(actAsTokenAtom)).toBeNull();
    expect(jotaiStore.get(currentUserAtom)).toBeNull();
  });
});
