// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as authService from "@/features/auth/auth.service";
import * as authStore from "@/features/auth/auth.store";
import { useActionAuth, useFormAuth } from "@/features/auth/use.auth";
import type { AuthUser } from "@/features/auth/auth.schema";

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }));

const USER: AuthUser = {
  id: "acc-1",
  email: "mika@example.com",
  status: "ACTIVE",
  role: "staff",
  permissions: ["user:read"],
  profile: { first_name: "Mika", last_name: null, photo: null },
};

let store: ReturnType<typeof createStore>;

const wrapper = ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
    <JotaiProvider store={store}>{children}</JotaiProvider>
  </QueryClientProvider>
);

beforeEach(() => {
  store = createStore();
  window.localStorage.clear();
  window.sessionStorage.clear();
});

afterEach(() => vi.restoreAllMocks());

describe("no token in the browser (BR2, AC3)", () => {
  it("sign-in puts only the user into the store: the token atoms stay empty", async () => {
    vi.spyOn(authService, "login").mockResolvedValue({ user: USER });
    const { result } = renderHook(() => useFormAuth(), { wrapper });

    await act(async () => {
      await result.current.login.mutateAsync({ email: "mika@example.com", password: "pw" });
    });

    expect(store.get(authStore.currentUserAtom)).toEqual(USER);
    expect(store.get(authStore.accessTokenAtom)).toBeNull();
    expect(store.get(authStore.effectiveTokenAtom)).toBeNull();
    expect(store.get(authStore.isAuthenticatedAtom)).toBe(true);
  });

  it("the login answer that the hook receives carries no token field", async () => {
    vi.spyOn(authService, "login").mockResolvedValue({ user: USER });
    const { result } = renderHook(() => useFormAuth(), { wrapper });
    let data: unknown;
    await act(async () => {
      data = await result.current.login.mutateAsync({ email: "mika@example.com", password: "pw" });
    });
    expect(JSON.stringify(data)).not.toMatch(/token/i);
  });

  it("sign-in writes nothing to localStorage, sessionStorage, or document.cookie", async () => {
    vi.spyOn(authService, "login").mockResolvedValue({ user: USER });
    const { result } = renderHook(() => useFormAuth(), { wrapper });
    await act(async () => {
      await result.current.login.mutateAsync({ email: "mika@example.com", password: "pw" });
    });
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
    expect(document.cookie).toBe("");
  });

  it("setSessionAtom takes a user and no tokens", () => {
    store.set(authStore.setSessionAtom, { user: USER });
    expect(store.get(authStore.accessTokenAtom)).toBeNull();
    expect(store.get(authStore.accessTokenExpiresAtAtom)).toBeNull();
    expect(store.get(authStore.currentUserAtom)).toEqual(USER);
  });
});

describe("logout (ADR 0033 §7, BR8)", () => {
  it("calls the logout server function once, then clears the user and the caches", async () => {
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    store.set(authStore.setSessionAtom, { user: USER });
    const { result } = renderHook(() => useActionAuth(), { wrapper });

    await act(async () => {
      await result.current.logout.mutateAsync();
    });

    expect(logout).toHaveBeenCalledTimes(1);
    expect(store.get(authStore.currentUserAtom)).toBeNull();
    expect(store.get(authStore.isAuthenticatedAtom)).toBe(false);
  });

  it("clears the user even when the logout call fails", async () => {
    vi.spyOn(authService, "logout").mockRejectedValue(new Error("network"));
    store.set(authStore.setSessionAtom, { user: USER });
    const { result } = renderHook(() => useActionAuth(), { wrapper });

    await act(async () => {
      await result.current.logout.mutateAsync().catch(() => undefined);
    });

    expect(store.get(authStore.currentUserAtom)).toBeNull();
  });
});
