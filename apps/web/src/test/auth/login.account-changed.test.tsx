/** @vitest-environment jsdom */
// FS02, FS04, r2-d2-F1: after a refresh answer of another account the tab stops at the login notice. The login route
// neither bootstraps the shared cookie nor redirects away, and the shell guard ends at the same URL.
import { QueryClient } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { RouterProvider, createMemoryHistory, createRootRoute, createRoute, createRouter } from "@tanstack/react-router";
import { createStore } from "jotai";
import { afterEach, describe, expect, it, vi } from "vitest";

// The page reads its search by the id of the real route; the test router has no such route, so the search is injected.
const searchMock = vi.hoisted(() => ({ value: {} as { next?: string; notice?: string } }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useSearch: () => searchMock.value,
}));

vi.mock("@/features/auth/components/login-form", () => ({ LoginForm: () => <form aria-label="login-form" /> }));

import { Route as LoginRoute } from "@/app/(auth)/login";
import { LoginPage } from "@/features/auth/components/login-page";
import { endSessionForAccountChange } from "@/features/auth/auth.account-changed";
import * as authService from "@/features/auth/auth.service";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

const BANNER = "Akun di tab ini berganti karena login di tab lain. Masuk lagi.";
// The `/me` account of the contract keeps a plain string email; only the sign-in user may hold null (BR43).
const userOf = (id: string): AuthUser & { email: string } => ({
  id,
  email: `${id}@example.test`,
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: id, last_name: null, photo: null },
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("login route with notice=account_changed", () => {
  const beforeLoad = LoginRoute.options.beforeLoad as unknown as (args: {
    context: { store: unknown; queryClient: QueryClient };
    search: { notice?: string };
  }) => Promise<void>;

  it("calls no refresh and throws no redirect", async () => {
    const me = vi.spyOn(authService, "me").mockResolvedValue({ account: { ...userOf("B"), created_at: "x" } });
    const store = createStore();

    await expect(
      beforeLoad({ context: { store, queryClient: new QueryClient() }, search: { notice: "account_changed" } }),
    ).resolves.toBeUndefined();

    expect(me).not.toHaveBeenCalled();
  });

  it("accepts the notice as an enum value and rejects anything else", () => {
    const validate = LoginRoute.options.validateSearch as unknown as { parse: (value: unknown) => unknown };
    expect(validate.parse({ notice: "account_changed" })).toEqual({ notice: "account_changed" });
    expect(() => validate.parse({ notice: "https://evil.example" })).toThrow();
  });
});

describe("LoginPage banner", () => {
  const renderAt = async (url: string, search: { notice?: string }) => {
    searchMock.value = search;
    const root = createRootRoute();
    const login = createRoute({
      getParentRoute: () => root,
      path: "/login",
      component: LoginPage,
    });
    const router = createRouter({ routeTree: root.addChildren([login]), history: createMemoryHistory({ initialEntries: [url] }) });
    render(<RouterProvider router={router} />);
    await screen.findByLabelText("login-form");
  };

  it("shows the account_changed text", async () => {
    await renderAt("/login?notice=account_changed", { notice: "account_changed" });
    expect(screen.getByText(BANNER)).toBeTruthy();
  });

  it("shows no such banner without the notice", async () => {
    await renderAt("/login", {});
    expect(screen.queryByText(BANNER)).toBeNull();
  });
});

describe("a login of another account in another tab ends at the same notice", () => {
  it("the tab ends its session and the login route then stays put without reading /me", async () => {
    vi.stubGlobal("location", { ...window.location, assign: vi.fn() });
    const store = createStore();
    store.set(currentUserAtom, userOf("A"));
    const me = vi.spyOn(authService, "me").mockResolvedValue({ account: { ...userOf("B"), created_at: "x" } });
    const beforeLoad = LoginRoute.options.beforeLoad as unknown as (args: {
      context: { store: unknown; queryClient: QueryClient };
      search: object;
    }) => Promise<void>;

    endSessionForAccountChange(store);
    expect(store.get(currentUserAtom)).toBeNull();

    // Even a redirect to /login without the notice (in-page, before the hard load) must not become account B.
    await expect(beforeLoad({ context: { store, queryClient: new QueryClient() }, search: { next: "/x" } })).resolves.toBeUndefined();
    expect(me).not.toHaveBeenCalled();
  });
});
