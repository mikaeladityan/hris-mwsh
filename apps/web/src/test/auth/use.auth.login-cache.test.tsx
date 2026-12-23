// @vitest-environment jsdom
import { dehydrate, hydrate, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { AuthUser } from "@/features/auth/auth.schema";
import { authQueries } from "@/features/auth/auth.queries";
import * as authService from "@/features/auth/auth.service";
import { resolveShell } from "@/features/auth/auth.shell";
import { useFormAuth } from "@/features/auth/use.auth";
import { MakeQueryClient } from "@/lib/query";

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));

const USER: AuthUser = {
  id: "acc-1",
  email: "mika@example.com",
  status: "ACTIVE",
  role: "staff",
  permissions: ["user:read"],
  profile: { first_name: "Mika", last_name: null, photo: null },
};
const ME = { account: USER } as Awaited<ReturnType<typeof authService.me>>;

afterEach(() => vi.restoreAllMocks());

// The tests use the app client: its retry keeps the broken refetch in flight, and the guard then joins it.

/** The browser cache after a server render of `/login` without a session: a failed `/me` entry with no `queryFn`. */
async function hydratedLoginClient(): Promise<QueryClient> {
  const server = new QueryClient();
  const refused = server.query({
    ...authQueries.me(),
    queryFn: () => Promise.reject(new ApiClientError(401, "Unauthorized")),
  });
  await expect(refused).rejects.toMatchObject({ status: 401 });
  const browser = MakeQueryClient();
  hydrate(browser, dehydrate(server, { shouldDehydrateQuery: () => true }));
  expect(browser.getQueryState(authQueries.me().queryKey)?.status).toBe("error");
  return browser;
}

describe("sign-in after a server-rendered login page", () => {
  it("the shell guard reads /me again and does not fail with a missing queryFn", async () => {
    const queryClient = await hydratedLoginClient();
    const store = createStore();
    vi.spyOn(authService, "login").mockResolvedValue({ user: USER });
    const me = vi.spyOn(authService, "me").mockResolvedValue(ME);
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>
        <JotaiProvider store={store}>{children}</JotaiProvider>
      </QueryClientProvider>
    );
    const { result } = renderHook(() => useFormAuth(), { wrapper });

    // The form runs the guard (`router.invalidate`) right after the mutation, in the same task.
    let outcome: unknown;
    await act(async () => {
      await result.current.login.mutateAsync({ identifier: "mika@example.com", password: "pw" });
      outcome = await resolveShell(store, queryClient).catch((error: unknown) => error);
    });

    expect(outcome).toBe("ready");
    expect(me).toHaveBeenCalledTimes(1);
  });

  it("the shell guard never reuses the /me answer of the previous account", async () => {
    const queryClient = MakeQueryClient();
    const store = createStore();
    queryClient.setQueryData(authQueries.me().queryKey, { account: { ...USER, id: "acc-old" } } as typeof ME);
    vi.spyOn(authService, "login").mockResolvedValue({ user: USER });
    vi.spyOn(authService, "me").mockResolvedValue(ME);
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>
        <JotaiProvider store={store}>{children}</JotaiProvider>
      </QueryClientProvider>
    );
    const { result } = renderHook(() => useFormAuth(), { wrapper });

    await act(async () => {
      await result.current.login.mutateAsync({ identifier: "mika@example.com", password: "pw" });
      await resolveShell(store, queryClient).catch(() => undefined);
    });

    expect(queryClient.getQueryData(authQueries.me().queryKey)).toEqual(ME);
  });
});
