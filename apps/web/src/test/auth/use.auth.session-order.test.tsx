/** @vitest-environment jsdom */
import { MutationCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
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
import { ApiClientError } from "@/lib/api";
import { useActionAuth, useFormAuth } from "@/features/auth/use.auth";
import * as authService from "@/features/auth/auth.service";
import { ACT_AS_KEY } from "@/features/me/act-as/act-as.queries";
import {
  accessTokenAtom,
  actAsGenerationAtom,
  actAsOwnUserAtom,
  actAsSessionAtom,
  actAsTokenAtom,
  beginActAsAtom,
  clearSessionAtom,
  currentUserAtom,
  effectiveTokenAtom,
  isActAsAtom,
} from "@/features/auth/auth.store";
import { currentRefreshSession } from "@/features/auth/auth.refresh-session";
import { enqueueCookieRequest } from "@/features/auth/auth.refresh-lock";
import type { AuthUser } from "@/features/auth/auth.schema";

const USER: AuthUser = {
  id: "u1",
  email: "a@example.test",
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: "A", last_name: null, photo: null },
};
const tokens = (accessToken: string) => ({ accountId: "u1", accessToken, refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 });
const LOGIN = { user: USER, ...tokens("LOGIN-TOKEN") };
const CREDENTIALS = { email: "a@example.test", password: "x" } as never;

// Every test settles all of its cookie requests, so the shared queue is empty again when the next one starts.
const hooks = { useActionAuth, useFormAuth };
afterEach(() => {
  vi.restoreAllMocks();
  navigateMock.mockClear();
});

function setup(mutationCache?: MutationCache) {
  const store = createStore();
  store.set(accessTokenAtom, "OWN-TOKEN");
  store.set(currentUserAtom, USER);
  const qc = new QueryClient({ ...(mutationCache ? { mutationCache } : {}), defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <JotaiProvider store={store}>{children}</JotaiProvider>
    </QueryClientProvider>
  );
  return { store, wrapper, qc };
}

function held<T>() {
  let resolve: (value: T) => void = () => undefined;
  let reject: (error: unknown) => void = () => undefined;
  const promise = new Promise<T>((done, fail) => { resolve = done; reject = fail; });
  return { promise, resolve, reject };
}

describe("cookie-changing auth requests from the real hooks", () => {
  it("login waits for a running refresh and the cookie requests keep the order of the tab", async () => {
    const { wrapper } = setup();
    const refreshHeld = held<ReturnType<typeof tokens>>();
    const order: string[] = [];
    vi.spyOn(authService, "refresh").mockImplementation(() => { order.push("refresh"); return refreshHeld.promise; });
    vi.spyOn(authService, "login").mockImplementation(async () => { order.push("login"); return LOGIN as never; });
    vi.spyOn(authService, "logout").mockImplementation(async () => { order.push("logout"); return undefined as never; });

    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    const form = renderHook(() => hooks.useFormAuth(), { wrapper });
    act(() => { action.result.current.refresh.mutate(); });
    await waitFor(() => expect(order).toEqual(["refresh"]));
    act(() => { form.result.current.login.mutate(CREDENTIALS); });
    act(() => { action.result.current.logout.mutate(); });
    // Login and logout are queued behind the running refresh.
    expect(order).toEqual(["refresh"]);

    refreshHeld.resolve(tokens("REFRESHED"));
    await waitFor(() => expect(order).toEqual(["refresh", "login", "logout"]));
  });

  it("a new login moves the session generation and installs the new session", async () => {
    const { store, wrapper } = setup();
    vi.spyOn(authService, "login").mockResolvedValue(LOGIN as never);
    const before = store.get(actAsGenerationAtom);
    const form = renderHook(() => hooks.useFormAuth(), { wrapper });
    await act(async () => { await form.result.current.login.mutateAsync(CREDENTIALS); });
    expect(store.get(actAsGenerationAtom)).toBe(before + 1);
    expect(store.get(accessTokenAtom)).toBe("LOGIN-TOKEN");
  });

  it("the login session is installed inside its queue slot: a queued logout bound to the previous session finds the new one and is skipped", async () => {
    const { store, wrapper } = setup();
    const loginHeld = held<typeof LOGIN>();
    const login = vi.spyOn(authService, "login").mockImplementation(() => loginHeld.promise as never);
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const form = renderHook(() => hooks.useFormAuth(), { wrapper });

    // The tab is signed out; an automatic logout is bound to that signed-out session and queued behind the login.
    store.set(clearSessionAtom);
    act(() => { form.result.current.login.mutate(CREDENTIALS); });
    await waitFor(() => expect(login).toHaveBeenCalledTimes(1));
    const signedOut = currentRefreshSession(store);
    const automatic = enqueueCookieRequest(() => authService.logout(), signedOut).catch((error: unknown) => error);

    loginHeld.resolve(LOGIN);
    // The slot of the login is released only after its session is in the store, so the logout sees a replaced session.
    expect(await automatic).toBeInstanceOf(Error);
    expect(logout).not.toHaveBeenCalled();
    expect(store.get(accessTokenAtom)).toBe("LOGIN-TOKEN");
    expect(store.get(currentUserAtom)?.id).toBe("u1");
  });

  it("a refresh action whose session was replaced applies nothing, starts no refresh for the new session and does not clear or redirect it", async () => {
    const { store, wrapper } = setup();
    const resolvers: Array<(value: ReturnType<typeof tokens>) => void> = [];
    // Only the first call is held. A regression that retries for the new session gets an immediate answer, so the call
    // count reports it and the shared cookie queue cannot stay blocked for the next tests.
    const refresh = vi.spyOn(authService, "refresh")
      .mockImplementationOnce(() => new Promise((done) => { resolvers.push(done); }))
      .mockResolvedValue(tokens("RETRY-FOR-THE-NEW-SESSION"));
    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    act(() => { action.result.current.refresh.mutate(); });
    await waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    store.set(accessTokenAtom, "NEW-ACCOUNT");
    store.set(currentUserAtom, { ...USER, id: "u2" });
    resolvers[0]?.(tokens("OLD-ACCOUNT-REFRESHED"));
    await waitFor(() => expect(action.result.current.refresh.isError).toBe(true));
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(store.get(accessTokenAtom)).toBe("NEW-ACCOUNT");
    expect(store.get(currentUserAtom)?.id).toBe("u2");
    expect(navigateMock).not.toHaveBeenCalled();
  });

  it("a rejection that arrives after the session was replaced is stale: it neither clears nor redirects the new session", async () => {
    const { store, wrapper } = setup();
    const calls: Array<{ reject: (error: unknown) => void }> = [];
    const refresh = vi.spyOn(authService, "refresh")
      .mockImplementationOnce(() => new Promise((_resolve, reject) => { calls.push({ reject }); }))
      .mockResolvedValue(tokens("RETRY-FOR-THE-NEW-SESSION"));
    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    act(() => { action.result.current.refresh.mutate(); });
    await waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    store.set(accessTokenAtom, "NEW-ACCOUNT");
    store.set(currentUserAtom, { ...USER, id: "u2" });
    calls[0]?.reject(new ApiClientError(401, "401 for the old account"));
    await waitFor(() => expect(action.result.current.refresh.isError).toBe(true));
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(store.get(accessTokenAtom)).toBe("NEW-ACCOUNT");
    expect(store.get(currentUserAtom)?.id).toBe("u2");
    expect(navigateMock).not.toHaveBeenCalled();
  });

  it("a rate limit (429) keeps the session and does not redirect; a real failure of the caller's own session clears it", async () => {
    const { store, wrapper } = setup();
    const refresh = vi.spyOn(authService, "refresh").mockRejectedValueOnce(new ApiClientError(429, "Too many requests"));
    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    await act(async () => { await action.result.current.refresh.mutateAsync().catch(() => undefined); });
    expect(store.get(accessTokenAtom)).toBe("OWN-TOKEN");
    expect(navigateMock).not.toHaveBeenCalled();

    refresh.mockRejectedValueOnce(new ApiClientError(401, "invalid refresh cookie"));
    await act(async () => { await action.result.current.refresh.mutateAsync().catch(() => undefined); });
    expect(store.get(accessTokenAtom)).toBeNull();
    expect(navigateMock).toHaveBeenCalledWith({ to: "/login" });
  });

  it("a logout callback that is held until the new login has finished does not send the new session to the login page", async () => {
    // The mutation cache holds every settled callback of the logout until the test releases it, after the login.
    const gate = held<void>();
    const mutationCache = new MutationCache({
      onSettled: async (_data, _error, _variables, _context, mutation) => {
        if (mutation.options.mutationKey?.[0] === "auth.logout") await gate.promise;
      },
    });
    const { store, wrapper } = setup(mutationCache);
    const order: string[] = [];
    vi.spyOn(authService, "logout").mockImplementation(async () => { order.push("logout"); return { ok: true } as never; });
    vi.spyOn(authService, "login").mockImplementation(async () => { order.push("login"); return LOGIN as never; });
    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    const form = renderHook(() => hooks.useFormAuth(), { wrapper });

    act(() => { action.result.current.logout.mutate(); });
    act(() => { form.result.current.login.mutate(CREDENTIALS); });
    // Both requests run, in order, while the callback of the logout is still held.
    await waitFor(() => expect(order).toEqual(["logout", "login"]));
    await waitFor(() => expect(store.get(accessTokenAtom)).toBe("LOGIN-TOKEN"));
    // The callback of the logout has not run yet: its mutation is still pending, and no redirect happened.
    expect(action.result.current.logout.isSuccess).toBe(false);
    expect(action.result.current.logout.isPending).toBe(true);
    expect(navigateMock.mock.calls).toEqual([]);

    // The old logout callback runs now, after the new login: it finds a signed-in tab and must not redirect it.
    gate.resolve();
    await waitFor(() => expect(action.result.current.logout.isSuccess).toBe(true));
    await waitFor(() => expect(form.result.current.login.isSuccess).toBe(true));
    expect(navigateMock.mock.calls).toEqual([]);
    expect(store.get(currentUserAtom)?.id).toBe("u1");
    expect(store.get(accessTokenAtom)).toBe("LOGIN-TOKEN");
  });

  it("a refresh action captures its session when it is called, not when Query runs it: a session change while the mutation waits stales it", async () => {
    // Query awaits the mutation cache's onMutate before it runs the mutation function; hold it by hand.
    const gate = held<void>();
    const mutationCache = new MutationCache({
      onMutate: async (_variables, mutation) => {
        if (mutation.options.mutationKey?.[0] === "auth.refresh") await gate.promise;
      },
    });
    const { store, wrapper } = setup(mutationCache);
    const refresh = vi.spyOn(authService, "refresh").mockResolvedValue(tokens("MUST-NOT-BE-REQUESTED"));
    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    act(() => { action.result.current.refresh.mutate(); });

    // The session is replaced while the mutation is paused.
    store.set(clearSessionAtom);
    store.set(accessTokenAtom, "NEW-ACCOUNT");
    store.set(currentUserAtom, { ...USER, id: "u2" });
    gate.resolve();

    await waitFor(() => expect(action.result.current.refresh.isError).toBe(true));
    // No refresh is requested for the new session, nothing is applied, and nothing is cleared or redirected.
    expect(refresh).not.toHaveBeenCalled();
    expect(store.get(accessTokenAtom)).toBe("NEW-ACCOUNT");
    expect(store.get(currentUserAtom)?.id).toBe("u2");
    expect(navigateMock).not.toHaveBeenCalled();
  });

  it("the refresh action's mutation variables and mutation key contain no bearer credential (the mutation's resulting data still holds the refreshed tokens)", async () => {
    const { store, wrapper, qc } = setup();
    store.set(beginActAsAtom, {
      user: { ...USER, id: "target" },
      token: "SECRET-ACT-AS-BEARER",
      session: { target: { id: "target", email: "t@example.test", name: "T" }, started_at: new Date(), expires_at: new Date() },
    });
    vi.spyOn(authService, "refresh").mockResolvedValue(tokens("SECRET-REFRESHED-BEARER"));
    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    await act(async () => { await action.result.current.refresh.mutateAsync(); });

    const refreshMutations = qc.getMutationCache().getAll().filter((mutation) => mutation.options.mutationKey?.[0] === "auth.refresh");
    expect(refreshMutations.length).toBeGreaterThan(0);
    for (const mutation of refreshMutations) {
      const retained = JSON.stringify({ variables: mutation.state.variables, key: mutation.options.mutationKey });
      expect(retained).not.toContain("SECRET-ACT-AS-BEARER");
      expect(retained).not.toContain("OWN-TOKEN");
      expect(retained).not.toContain("SECRET-REFRESHED-BEARER");
      // The variable is a plain session identity (the generation number).
      expect(mutation.state.variables).toEqual({ sessionKey: String(store.get(actAsGenerationAtom)) });
    }
  });

  it("a login after an act-as session never exposes a state that pairs the new account with the old act-as token: every snapshot is consistent", async () => {
    const { store, wrapper } = setup();
    store.set(beginActAsAtom, {
      user: { ...USER, id: "target" },
      token: "ACT-TOKEN",
      session: { target: { id: "target", email: "t@example.test", name: "T" }, started_at: new Date(), expires_at: new Date() },
    });
    vi.spyOn(authService, "login").mockResolvedValue({ ...LOGIN, user: { ...USER, id: "b" } } as never);

    // Every change of any atom that makes up the identity records a snapshot of all of them.
    const snapshots: Array<{ user: string | undefined; effective: string | null; actAs: boolean; actAsToken: string | null; own: string | null }> = [];
    const record = () => snapshots.push({
      user: store.get(currentUserAtom)?.id,
      effective: store.get(effectiveTokenAtom),
      actAs: store.get(isActAsAtom),
      actAsToken: store.get(actAsTokenAtom),
      own: store.get(accessTokenAtom),
    });
    const stops = [currentUserAtom, effectiveTokenAtom, isActAsAtom, actAsTokenAtom, accessTokenAtom, actAsSessionAtom, actAsOwnUserAtom].map((atom) => store.sub(atom, record));
    const form = renderHook(() => hooks.useFormAuth(), { wrapper });
    await act(async () => { await form.result.current.login.mutateAsync(CREDENTIALS); });
    stops.forEach((stop) => stop());

    expect(snapshots.length).toBeGreaterThan(0);
    for (const snapshot of snapshots) {
      if (snapshot.user === "b") {
        // The new account is never seen with the old act-as state or its token.
        expect(snapshot.actAs).toBe(false);
        expect(snapshot.actAsToken).toBeNull();
        expect(snapshot.effective).toBe("LOGIN-TOKEN");
        expect(snapshot.own).toBe("LOGIN-TOKEN");
      }
      // And the old act-as token is never the effective token of a snapshot without act-as.
      if (!snapshot.actAs) expect(snapshot.effective).not.toBe("ACT-TOKEN");
    }
    expect(snapshots.at(-1)).toMatchObject({ user: "b", effective: "LOGIN-TOKEN", actAs: false });
  });

  it("a login after an act-as session leaves no act-as state: the effective token is the new account's, act-as is off, the target is gone", async () => {
    const { store, wrapper, qc } = setup();
    store.set(beginActAsAtom, {
      user: { ...USER, id: "target" },
      token: "ACT-TOKEN",
      session: { target: { id: "target", email: "t@example.test", name: "T" }, started_at: new Date(), expires_at: new Date() },
    });
    qc.setQueryData([ACT_AS_KEY, "status"], { session: "of the target" });
    expect(store.get(effectiveTokenAtom)).toBe("ACT-TOKEN");
    vi.spyOn(authService, "login").mockResolvedValue({ ...LOGIN, user: { ...USER, id: "b" } } as never);
    const form = renderHook(() => hooks.useFormAuth(), { wrapper });
    await act(async () => { await form.result.current.login.mutateAsync(CREDENTIALS); });

    expect(store.get(effectiveTokenAtom)).toBe("LOGIN-TOKEN");
    expect(store.get(isActAsAtom)).toBe(false);
    expect(store.get(actAsTokenAtom)).toBeNull();
    expect(store.get(actAsSessionAtom)).toBeNull();
    expect(store.get(actAsOwnUserAtom)).toBeNull();
    expect(store.get(currentUserAtom)?.id).toBe("b");
    expect(qc.getQueryData([ACT_AS_KEY, "status"])).toBeUndefined();
  });

  it("a refresh action of the live session still applies its tokens", async () => {
    const { store, wrapper } = setup();
    vi.spyOn(authService, "refresh").mockResolvedValue(tokens("OWN-REFRESHED"));
    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    await act(async () => { await action.result.current.refresh.mutateAsync(); });
    expect(store.get(accessTokenAtom)).toBe("OWN-REFRESHED");
  });

  it("logout during act-as and a login made meanwhile, each held by hand: the order is logout, then login, and the login's user and token survive", async () => {
    const { store, wrapper } = setup();
    store.set(beginActAsAtom, {
      user: { ...USER, id: "target" },
      token: "ACT-TOKEN",
      session: { target: { id: "target", email: "t@example.test", name: "T" }, started_at: new Date(), expires_at: new Date() },
    });
    const order: string[] = [];
    const endHeld = held<{ ended: boolean }>();
    const logoutHeld = held<{ ok: boolean }>();
    const loginHeld = held<typeof LOGIN>();
    vi.mocked(actAsService.endSession).mockImplementation((token) => { order.push(`endSession ${token}`); return endHeld.promise as never; });
    vi.spyOn(authService, "logout").mockImplementation(() => { order.push("logout start"); return logoutHeld.promise.finally(() => order.push("logout end")) as never; });
    vi.spyOn(authService, "login").mockImplementation(() => { order.push("login start"); return loginHeld.promise.finally(() => order.push("login end")) as never; });

    const action = renderHook(() => hooks.useActionAuth(), { wrapper });
    const form = renderHook(() => hooks.useFormAuth(), { wrapper });
    act(() => { action.result.current.logout.mutate(); });
    await waitFor(() => expect(order).toEqual(["endSession ACT-TOKEN"]));
    // The login is made while the act-as end is still pending: it must wait for the whole logout.
    act(() => { form.result.current.login.mutate(CREDENTIALS); });
    expect(order).toEqual(["endSession ACT-TOKEN"]);

    endHeld.resolve({ ended: true });
    await waitFor(() => expect(order).toEqual(["endSession ACT-TOKEN", "logout start"]));
    // The logout is still running: the login has not started.
    expect(order).not.toContain("login start");

    logoutHeld.resolve({ ok: true });
    await waitFor(() => expect(order).toContain("login start"));
    expect(order.indexOf("logout end")).toBeLessThan(order.indexOf("login start"));
    // Between the two the tab is signed out and was sent to the login page, once.
    expect(store.get(currentUserAtom)).toBeNull();
    expect(navigateMock.mock.calls).toEqual([[{ to: "/login" }]]);

    loginHeld.resolve(LOGIN);
    await waitFor(() => expect(store.get(accessTokenAtom)).toBe("LOGIN-TOKEN"));
    expect(store.get(currentUserAtom)?.id).toBe("u1");
    expect(navigateMock.mock.calls).toEqual([[{ to: "/login" }]]);
  });
});
