/** @vitest-environment jsdom */
// FS02, #387: the real login and logout actions post one signal to the other tabs, with no token in it.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
}));

import { registerAuthCrossTab } from "@/features/auth/auth.cross-tab";
import * as authService from "@/features/auth/auth.service";
import { useActionAuth, useFormAuth } from "@/features/auth/use.auth";

const posted: unknown[] = [];
class FakeChannel {
  postMessage(data: unknown) {
    posted.push(data);
  }
  addEventListener() {}
  removeEventListener() {}
  close() {}
}

beforeEach(() => {
  posted.length = 0;
  vi.stubGlobal("BroadcastChannel", FakeChannel);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const setup = () => {
  const store = createStore();
  const qc = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  registerAuthCrossTab(store, qc);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return wrapper;
};

describe("auth actions post a cross-tab signal", () => {
  it("a successful login posts the account id only", async () => {
    vi.spyOn(authService, "login").mockResolvedValue({
      user: { id: "acc-1", email: "a@example.test", status: "ACTIVE", role: "manager", permissions: [], profile: { first_name: "A", last_name: null, photo: null } },
      accessToken: "SECRET-ACCESS",
      refreshToken: "SECRET-REFRESH",
      accessTokenExpiresIn: 60,
      refreshTokenExpiresIn: 600,
    } as never);
    const { result } = renderHook(() => useFormAuth(), { wrapper: setup() });
    await act(async () => {
      await result.current.login.mutateAsync({ email: "a@example.test", password: "x" } as never);
    });
    expect(posted).toEqual([{ type: "login", accountId: "acc-1" }]);
  });

  it("a successful logout posts logout; a failed one posts nothing", async () => {
    const spy = vi.spyOn(authService, "logout").mockResolvedValueOnce({} as never);
    const { result } = renderHook(() => useActionAuth(), { wrapper: setup() });
    await act(async () => {
      await result.current.logout.mutateAsync();
    });
    expect(posted).toEqual([{ type: "logout" }]);

    posted.length = 0;
    spy.mockRejectedValueOnce(new Error("boom"));
    await act(async () => {
      await result.current.logout.mutateAsync().catch(() => undefined);
    });
    await waitFor(() => expect(result.current.logout.isError).toBe(true));
    expect(posted).toEqual([]);
  });
});
