/** @vitest-environment jsdom */
// The browser drops its push subscription before it calls the logout server function (BR40, AC60, AC76).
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
vi.mock("@/features/me/notification/push-browser", () => ({ dropPushSubscription: vi.fn() }));

import * as authService from "@/features/auth/auth.service";
import { useActionAuth } from "@/features/auth/use.auth";
import { dropPushSubscription } from "@/features/me/notification/push-browser";

const HASH = "d395ac524dac9139c469d2b782e9933fe7574b117a28ba61bf44291640ce27ce";

function setup() {
  const store = createStore();
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return { wrapper };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.resetAllMocks();
});

describe("logout and the push subscription of the browser", () => {
  it("unsubscribes the browser first, then calls the logout with the endpoint hash", async () => {
    const order: string[] = [];
    vi.mocked(dropPushSubscription).mockImplementation(async () => {
      order.push("unsubscribe");
      return HASH;
    });
    const logout = vi.spyOn(authService, "logout").mockImplementation(async () => {
      order.push("logoutFn");
      return { ok: true };
    });
    const { wrapper } = setup();

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(order).toEqual(["unsubscribe", "logoutFn"]);
    expect(logout).toHaveBeenCalledWith(HASH);
  });

  it("calls the logout without a hash when the browser has no subscription", async () => {
    vi.mocked(dropPushSubscription).mockResolvedValue(undefined);
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const { wrapper } = setup();

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(logout).toHaveBeenCalledWith(undefined);
  });

  it("still logs out when the browser step throws (a failure never blocks the logout, BR40)", async () => {
    vi.mocked(dropPushSubscription).mockRejectedValue(new Error("no service worker"));
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const { wrapper } = setup();

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(logout).toHaveBeenCalledWith(undefined);
  });
});
