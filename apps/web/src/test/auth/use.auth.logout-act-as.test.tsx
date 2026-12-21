/** @vitest-environment jsdom */
// Logout during act-as. The BFF ends the act-as session before it signs out (ADR 0033 §7). The tab makes one call
// and holds no act-as token (AC3). The server order has its own test in `auth-session.server.test.ts`.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const navigateMock = vi.hoisted(() => vi.fn());
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigateMock,
}));
vi.mock("@/features/me/act-as/act-as.service", () => ({
  status: vi.fn(),
  listTargets: vi.fn(),
  startSession: vi.fn(),
  resumeSession: vi.fn(),
  endSession: vi.fn(),
}));

import * as actAsService from "@/features/me/act-as/act-as.service";
import * as authService from "@/features/auth/auth.service";
import { actAsSessionAtom, beginActAsAtom, currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { useActionAuth } from "@/features/auth/use.auth";

const OWN_USER: AuthUser = {
  id: "own",
  email: "budi@example.test",
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: "Budi", last_name: null, photo: null },
};
const TARGET_USER: AuthUser = { ...OWN_USER, id: "t1", email: "sari@example.test", role: "staff" };

function setup() {
  const store = createStore();
  store.set(currentUserAtom, OWN_USER);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return { store, qc, wrapper };
}

function beginActAs(store: ReturnType<typeof createStore>) {
  store.set(beginActAsAtom, {
    user: TARGET_USER,
    session: {
      target: { id: "t1", email: "sari@example.test", name: "Sari" },
      started_at: new Date("2026-11-17T09:00:00.000Z"),
      expires_at: new Date("2026-11-17T10:00:00.000Z"),
    },
  });
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("logout during act-as (F3)", () => {
  it("makes one logout call, does not call the act-as end itself, and clears the act-as state", async () => {
    const { store, wrapper } = setup();
    beginActAs(store);
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(logout).toHaveBeenCalledTimes(1);
    expect(actAsService.endSession).not.toHaveBeenCalled();
    expect(store.get(actAsSessionAtom)).toBeNull();
    expect(store.get(currentUserAtom)).toBeNull();
  });

  it("still clears the act-as state when the logout call fails", async () => {
    const { store, wrapper } = setup();
    beginActAs(store);
    vi.spyOn(authService, "logout").mockRejectedValue(new Error("offline"));

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isError || result.current.logout.isSuccess).toBe(true));
    expect(store.get(actAsSessionAtom)).toBeNull();
    expect(store.get(currentUserAtom)).toBeNull();
  });

  it("does not call the act-as end in the own session", async () => {
    vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const { wrapper } = setup();

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(actAsService.endSession).not.toHaveBeenCalled();
  });
});
