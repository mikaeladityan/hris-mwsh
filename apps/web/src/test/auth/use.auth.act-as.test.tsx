/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => vi.fn(),
}));
import * as authService from "@/features/auth/auth.service";
import { ACT_AS_KEY } from "@/features/me/act-as/act-as.queries";
import { ACT_AS_GRANT_KEY } from "@/features/user/act-as-grant/act-as-grant.queries";
import { accessTokenAtom, currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { useActionAuth, useFormAuth } from "@/features/auth/use.auth";

const OWN_USER: AuthUser = {
  id: "own",
  email: "budi@example.test",
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: "Budi", last_name: null, photo: null },
};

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

function seedActAsCaches(qc: QueryClient) {
  qc.setQueryData([ACT_AS_KEY, "status"], { can_start: true, session: null });
  qc.setQueryData([ACT_AS_KEY, "targets", { page: 1, take: 20 }], { items: [] });
  qc.setQueryData([ACT_AS_GRANT_KEY, "acc-1"], { division_ids: [] });
}

afterEach(() => vi.restoreAllMocks());

describe("act-as caches across login and logout (F1)", () => {
  it("logout removes the act-as status, targets, and grant caches", async () => {
    vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const { qc, wrapper } = setup();
    seedActAsCaches(qc);

    const { result } = renderHook(() => useActionAuth(), { wrapper });
    result.current.logout.mutate();

    await waitFor(() => expect(result.current.logout.isSuccess).toBe(true));
    expect(qc.getQueryData([ACT_AS_KEY, "status"])).toBeUndefined();
    expect(qc.getQueryData([ACT_AS_KEY, "targets", { page: 1, take: 20 }])).toBeUndefined();
    expect(qc.getQueryData([ACT_AS_GRANT_KEY, "acc-1"])).toBeUndefined();
  });

  it("login removes the act-as status, targets, and grant caches", async () => {
    vi.spyOn(authService, "login").mockResolvedValue({
      user: OWN_USER,
      accessToken: "NEW",
      refreshToken: "r",
      accessTokenExpiresIn: 60,
      refreshTokenExpiresIn: 600,
    });
    const { qc, wrapper } = setup();
    seedActAsCaches(qc);

    const { result } = renderHook(() => useFormAuth(), { wrapper });
    result.current.login.mutate({ email: "budi@example.test", password: "x" });

    await waitFor(() => expect(result.current.login.isSuccess).toBe(true));
    expect(qc.getQueryData([ACT_AS_KEY, "status"])).toBeUndefined();
    expect(qc.getQueryData([ACT_AS_KEY, "targets", { page: 1, take: 20 }])).toBeUndefined();
    expect(qc.getQueryData([ACT_AS_GRANT_KEY, "acc-1"])).toBeUndefined();
  });
});
