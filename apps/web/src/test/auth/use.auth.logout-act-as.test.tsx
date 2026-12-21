/** @vitest-environment jsdom */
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
import {
  accessTokenAtom,
  actAsTokenAtom,
  beginActAsAtom,
  currentUserAtom,
  effectiveTokenAtom,
} from "@/features/auth/auth.store";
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
  store.set(accessTokenAtom, "OWN-TOKEN");
  store.set(currentUserAtom, OWN_USER);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return { store, qc, wrapper };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("logout during act-as (F3)", () => {
  it("ends the act-as session with the own token first, then logs out", async () => {
    const calls: string[] = [];
    let tokenAtEnd: string | null = null;
    const { store, wrapper } = setup();
    store.set(beginActAsAtom, {
      user: TARGET_USER,
      token: "ACT-TOKEN",
      session: {
        target: { id: "t1", email: "sari@example.test", name: "Sari" },
        started_at: new Date("2026-11-17T09:00:00.000Z"),
        expires_at: new Date("2026-11-17T10:00:00.000Z"),
      },
    });
    vi.mocked(actAsService.endSession).mockImplementation(async () => {
      calls.push("endSession");
      tokenAtEnd = store.get(effectiveTokenAtom);
      return { ended: true };
    });
    vi.spyOn(authService, "logout").mockImplementation(async () => {
      calls.push("logout");
      return { ok: true };
    });

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(calls).toEqual(["endSession", "logout"]);
    expect(tokenAtEnd).toBe("OWN-TOKEN");
    // The act-as token is captured before it is released and sent explicitly, so the DELETE can never need a refresh.
    expect(actAsService.endSession).toHaveBeenCalledWith("ACT-TOKEN");
    expect(store.get(actAsTokenAtom)).toBeNull();
  });

  it("still logs out when the act-as end fails", async () => {
    const { store, wrapper } = setup();
    store.set(beginActAsAtom, {
      user: TARGET_USER,
      token: "ACT-TOKEN",
      session: {
        target: { id: "t1", email: "sari@example.test", name: "Sari" },
        started_at: new Date("2026-11-17T09:00:00.000Z"),
        expires_at: new Date("2026-11-17T10:00:00.000Z"),
      },
    });
    vi.mocked(actAsService.endSession).mockRejectedValue(new Error("offline"));
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(logout).toHaveBeenCalledTimes(1);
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
