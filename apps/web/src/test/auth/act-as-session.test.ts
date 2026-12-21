// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider, atom } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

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
import { resolveShell } from "@/features/auth/auth.shell";
import {
  accessTokenAtom,
  actAsCanStartAtom,
  actAsEndedAtom,
  actAsSessionAtom,
  actAsTokenAtom,
  beginActAsAtom,
  clearSessionAtom,
  currentUserAtom,
  effectiveTokenAtom,
  endActAsAtom,
  isActAsAtom,
  permissionsAtom,
} from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { useActAsLifecycle, useActAsSession } from "@/features/me/act-as/use.act-as-session";
import { notificationAtom } from "@/shared/store";

/** Feature flag read straight from the user's `/me` features (the app no longer has a dedicated atom). */
const sampleFlagAtom = atom((get) => (get(currentUserAtom)?.features as Record<string, boolean> | undefined)?.sample_flag === true);

const TARGET = { id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11", email: "sari@example.test", name: "Sari" };
const STARTED_AT = new Date("2026-11-17T09:00:00.000Z");
const EXPIRES_AT = new Date("2026-11-17T10:00:00.000Z");
const SESSION_RESPONSE = {
  tokens: { accessToken: "ACT-TOKEN", accessTokenExpiresIn: 3600 },
  started_at: STARTED_AT,
  expires_at: EXPIRES_AT,
  target: TARGET,
};
const STATE = { target: TARGET, started_at: STARTED_AT, expires_at: EXPIRES_AT };

function makeUser(overrides: Partial<AuthUser> = {}): AuthUser {
  return {
    id: "own",
    email: "budi@example.test",
    status: "ACTIVE",
    role: "manager",
    permissions: ["user:read"],
    profile: { first_name: "Budi", last_name: null, photo: null },
    ...overrides,
  };
}
const OWN_USER = makeUser();
const TARGET_USER = makeUser({ id: TARGET.id, email: TARGET.email, role: "staff", permissions: ["po:read"] });

function ownSessionStore() {
  const store = createStore();
  store.set(accessTokenAtom, "OWN-TOKEN");
  store.set(currentUserAtom, OWN_USER);
  return store;
}

function makeWrapper(store = ownSessionStore()) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) =>
    createElement(QueryClientProvider, { client: qc }, createElement(JotaiProvider, { store }, children));
  return { store, qc, wrapper };
}

beforeEach(() => {
  // Pin Date inside the session window (09:00Z to 10:00Z): the lifecycle timer reads Date.now() against expires_at.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-11-17T09:30:00.000Z"));
  vi.mocked(actAsService.endSession).mockResolvedValue({ ended: true });
  vi.mocked(actAsService.status).mockResolvedValue({ can_start: true, session: null });
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

describe("act-as store", () => {
  it("begin keeps the own user and shows the target's permissions", () => {
    const store = ownSessionStore();

    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });

    expect(store.get(isActAsAtom)).toBe(true);
    expect(store.get(effectiveTokenAtom)).toBe("ACT-TOKEN");
    expect(store.get(accessTokenAtom)).toBe("OWN-TOKEN");
    expect(store.get(currentUserAtom)).toEqual(TARGET_USER);
    expect(store.get(permissionsAtom)).toEqual(["po:read"]);
  });

  it("end restores the own user and the own token, and records the end", () => {
    const store = ownSessionStore();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });

    store.set(endActAsAtom);

    expect(store.get(isActAsAtom)).toBe(false);
    expect(store.get(actAsSessionAtom)).toBeNull();
    expect(store.get(effectiveTokenAtom)).toBe("OWN-TOKEN");
    expect(store.get(currentUserAtom)).toEqual(OWN_USER);
    expect(store.get(actAsEndedAtom)).not.toBeNull();
  });

  it("a second begin does not replace the saved own user with the target", () => {
    const store = ownSessionStore();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN-2", session: STATE });

    store.set(endActAsAtom);

    expect(store.get(currentUserAtom)).toEqual(OWN_USER);
  });

  it("end without a session records nothing", () => {
    const store = ownSessionStore();

    store.set(endActAsAtom);

    expect(store.get(actAsEndedAtom)).toBeNull();
    expect(store.get(currentUserAtom)).toEqual(OWN_USER);
  });

  it("clearSession drops the act-as state with the own session", () => {
    const store = ownSessionStore();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });

    store.set(clearSessionAtom);

    expect(store.get(actAsTokenAtom)).toBeNull();
    expect(store.get(actAsSessionAtom)).toBeNull();
    expect(store.get(accessTokenAtom)).toBeNull();
    expect(store.get(currentUserAtom)).toBeNull();
  });
});

describe("resolveShell during act-as", () => {
  it("reads /me of the target with the act-as token, never the own session", async () => {
    const store = ownSessionStore();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });
    const own = vi.spyOn(authService, "me");
    const target = vi.spyOn(authService, "meWithActAsToken").mockResolvedValue({ account: { ...TARGET_USER, created_at: "x" } });

    await expect(resolveShell(store, new QueryClient())).resolves.toBe("ready");
    expect(target).toHaveBeenCalledWith("ACT-TOKEN");
    expect(own).not.toHaveBeenCalled();
  });
});

describe("useActAsSession", () => {
  it("start reads the target with the act-as token, stores the session, clears the cache, and goes to /", async () => {
    vi.mocked(actAsService.startSession).mockResolvedValueOnce(SESSION_RESPONSE);
    const me = vi.spyOn(authService, "meWithActAsToken").mockResolvedValueOnce({ account: { ...TARGET_USER, created_at: "x" } });
    const { store, qc, wrapper } = makeWrapper();
    qc.setQueryData(["po.list"], { items: ["own data"] });

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    await act(() => result.current.start(TARGET.id));

    expect(actAsService.startSession).toHaveBeenCalledWith({ target_account_id: TARGET.id });
    expect(me).toHaveBeenCalledWith("ACT-TOKEN");
    expect(store.get(actAsTokenAtom)).toBe("ACT-TOKEN");
    expect(store.get(actAsSessionAtom)).toEqual(STATE);
    expect(store.get(currentUserAtom)).toMatchObject({ id: TARGET.id, permissions: ["po:read"] });
    expect(qc.getQueryData(["po.list"])).toBeUndefined();
    expect(navigateMock).toHaveBeenCalledWith({ to: "/" });
  });

  it("start ends the new session on the server when the target user cannot be read", async () => {
    vi.mocked(actAsService.startSession).mockResolvedValueOnce(SESSION_RESPONSE);
    vi.spyOn(authService, "meWithActAsToken").mockRejectedValueOnce(new Error("boom"));
    const { store, wrapper } = makeWrapper();

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    await expect(act(() => result.current.start(TARGET.id))).rejects.toThrow("boom");

    expect(store.get(actAsTokenAtom)).toBeNull();
    expect(actAsService.endSession).toHaveBeenCalledTimes(1);
  });

  it("a start response that arrives after logout installs nothing and ends the new server session", async () => {
    let resolveStart: (value: typeof SESSION_RESPONSE) => void = () => {};
    vi.mocked(actAsService.startSession).mockImplementationOnce(() => new Promise((resolve) => { resolveStart = resolve; }));
    const me = vi.spyOn(authService, "meWithActAsToken");
    const { store, wrapper } = makeWrapper();

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    let pending: Promise<void> = Promise.resolve();
    act(() => { pending = result.current.start(TARGET.id); });
    await waitFor(() => expect(actAsService.startSession).toHaveBeenCalledTimes(1));
    act(() => store.set(clearSessionAtom));
    await act(async () => {
      resolveStart(SESSION_RESPONSE);
      await pending;
    });

    expect(store.get(actAsTokenAtom)).toBeNull();
    expect(me).not.toHaveBeenCalled();
    expect(actAsService.endSession).toHaveBeenCalledTimes(1);
    expect(navigateMock).not.toHaveBeenCalled();
  });

  it("a start response that arrives after an end installs nothing", async () => {
    let resolveStart: (value: typeof SESSION_RESPONSE) => void = () => {};
    vi.mocked(actAsService.startSession).mockImplementationOnce(() => new Promise((resolve) => { resolveStart = resolve; }));
    const { store, wrapper } = makeWrapper();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "OLD-ACT", session: STATE });

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    let pending: Promise<void> = Promise.resolve();
    act(() => { pending = result.current.start(TARGET.id); });
    await waitFor(() => expect(actAsService.startSession).toHaveBeenCalledTimes(1));
    act(() => store.set(endActAsAtom));
    await act(async () => {
      resolveStart(SESSION_RESPONSE);
      await pending;
    });

    expect(store.get(actAsTokenAtom)).toBeNull();
  });

  it("Kembali ke akun saya restores the own session, then calls DELETE with the act-as token of that session", async () => {
    const { store, wrapper } = makeWrapper();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    await act(() => result.current.end());

    expect(actAsService.endSession).toHaveBeenCalledWith("ACT-TOKEN");
    expect(store.get(currentUserAtom)).toEqual(OWN_USER);
    expect(actAsService.endSession).toHaveBeenCalledTimes(1);
  });

  it("end stays a local end when the DELETE fails", async () => {
    const { store, wrapper } = makeWrapper();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });
    vi.mocked(actAsService.endSession).mockRejectedValueOnce(new Error("offline"));

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    await act(() => result.current.end());

    expect(store.get(isActAsAtom)).toBe(false);
  });
});

describe("useActAsLifecycle", () => {
  it("resumes an active session once after a reload (Q19)", async () => {
    vi.mocked(actAsService.status).mockResolvedValue({
      can_start: true,
      session: { target: TARGET, started_at: STARTED_AT, expires_at: EXPIRES_AT },
    });
    vi.mocked(actAsService.resumeSession).mockResolvedValueOnce(SESSION_RESPONSE);
    const me = vi.spyOn(authService, "meWithActAsToken").mockResolvedValue({ account: { ...TARGET_USER, created_at: "x" } });
    const { store, wrapper } = makeWrapper();

    renderHook(() => useActAsLifecycle(), { wrapper });

    await waitFor(() => expect(store.get(actAsTokenAtom)).toBe("ACT-TOKEN"));
    expect(me).toHaveBeenCalledWith("ACT-TOKEN");
    expect(store.get(currentUserAtom)).toMatchObject({ id: TARGET.id });

    act(() => store.set(endActAsAtom));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(actAsService.resumeSession).toHaveBeenCalledTimes(1);
  });

  it("does not resume when the status has no session", async () => {
    const { store, wrapper } = makeWrapper();

    renderHook(() => useActAsLifecycle(), { wrapper });

    await waitFor(() => expect(actAsService.status).toHaveBeenCalledTimes(1));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(actAsService.resumeSession).not.toHaveBeenCalled();
    expect(store.get(isActAsAtom)).toBe(false);
  });

  it("keeps can_start of the status in the store, and false during act-as (BR13 UX)", async () => {
    vi.mocked(actAsService.status).mockResolvedValue({ can_start: true, session: null });
    const { store, wrapper } = makeWrapper();

    renderHook(() => useActAsLifecycle(), { wrapper });

    await waitFor(() => expect(store.get(actAsCanStartAtom)).toBe(true));
    act(() => store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE }));
    await waitFor(() => expect(store.get(actAsCanStartAtom)).toBe(false));
  });

  it("does not read the status before the own user is loaded", () => {
    const store = createStore();
    const { wrapper } = makeWrapper(store);

    renderHook(() => useActAsLifecycle(), { wrapper });

    expect(actAsService.status).not.toHaveBeenCalled();
  });

  it("ends the session at expires_at and calls DELETE with the act-as token of that session (AC20)", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    vi.setSystemTime(new Date(EXPIRES_AT.getTime() - 60_000));
    const { store, wrapper } = makeWrapper();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });

    renderHook(() => useActAsLifecycle(), { wrapper });
    expect(store.get(isActAsAtom)).toBe(true);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });

    expect(store.get(isActAsAtom)).toBe(false);
    expect(store.get(currentUserAtom)).toEqual(OWN_USER);
    expect(actAsService.endSession).toHaveBeenCalledWith("ACT-TOKEN");
    expect(actAsService.endSession).toHaveBeenCalledTimes(1);
  });

  it("on any end: clears the cache, toasts, and goes to /user", async () => {
    const { store, qc, wrapper } = makeWrapper();
    store.set(beginActAsAtom, { user: TARGET_USER, token: "ACT-TOKEN", session: STATE });
    qc.setQueryData(["po.list"], { items: ["target data"] });
    renderHook(() => useActAsLifecycle(), { wrapper });

    act(() => store.set(endActAsAtom));

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith({ to: "/user" }));
    expect(qc.getQueryData(["po.list"])).toBeUndefined();
    expect(store.get(notificationAtom).message).toBe("Sesi act-as berakhir");
    expect(actAsService.endSession).not.toHaveBeenCalled();
  });
});

// BR5 web side (N6): a feature flag follows the user shown, so act-as start, resume, and end replace it.
describe("a feature flag during act-as", () => {
  const withFlag = (user: AuthUser, flag: boolean): AuthUser => ({ ...user, features: { sample_flag: flag } });
  const targetAnswer = (flag?: boolean) => ({
    account: { ...(flag === undefined ? TARGET_USER : withFlag(TARGET_USER, flag)), created_at: "x" },
  });

  it("start shows the flag of the target, not the flag of the own user", async () => {
    vi.mocked(actAsService.startSession).mockResolvedValueOnce(SESSION_RESPONSE);
    vi.spyOn(authService, "meWithActAsToken").mockResolvedValueOnce(targetAnswer(false));
    const store = ownSessionStore();
    store.set(currentUserAtom, withFlag(OWN_USER, true));
    const { wrapper } = makeWrapper(store);

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    await act(() => result.current.start(TARGET.id));

    expect(store.get(sampleFlagAtom)).toBe(false);
  });

  it("start reads a missing flag of the target as false", async () => {
    vi.mocked(actAsService.startSession).mockResolvedValueOnce(SESSION_RESPONSE);
    vi.spyOn(authService, "meWithActAsToken").mockResolvedValueOnce(targetAnswer());
    const store = ownSessionStore();
    store.set(currentUserAtom, withFlag(OWN_USER, true));
    const { wrapper } = makeWrapper(store);

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    await act(() => result.current.start(TARGET.id));

    expect(store.get(sampleFlagAtom)).toBe(false);
  });

  it("start shows a true flag of the target", async () => {
    vi.mocked(actAsService.startSession).mockResolvedValueOnce(SESSION_RESPONSE);
    vi.spyOn(authService, "meWithActAsToken").mockResolvedValueOnce(targetAnswer(true));
    const { store, wrapper } = makeWrapper();

    const { result } = renderHook(() => useActAsSession(), { wrapper });
    await act(() => result.current.start(TARGET.id));

    expect(store.get(sampleFlagAtom)).toBe(true);
  });

  it("resume after a reload shows the flag of the target", async () => {
    vi.mocked(actAsService.status).mockResolvedValue({
      can_start: true,
      session: { target: TARGET, started_at: STARTED_AT, expires_at: EXPIRES_AT },
    });
    vi.mocked(actAsService.resumeSession).mockResolvedValueOnce(SESSION_RESPONSE);
    vi.spyOn(authService, "meWithActAsToken").mockResolvedValue(targetAnswer(true));
    const { store, wrapper } = makeWrapper();

    renderHook(() => useActAsLifecycle(), { wrapper });

    await waitFor(() => expect(store.get(sampleFlagAtom)).toBe(true));
  });

  it("end restores the own user with a false flag until /me answers again", () => {
    const store = ownSessionStore();
    store.set(currentUserAtom, withFlag(OWN_USER, true));
    store.set(beginActAsAtom, { user: withFlag(TARGET_USER, true), token: "ACT-TOKEN", session: STATE });
    expect(store.get(sampleFlagAtom)).toBe(true);

    store.set(endActAsAtom);

    expect(store.get(currentUserAtom)?.id).toBe("own");
    expect(store.get(sampleFlagAtom)).toBe(false);
  });

  it("an end reads /me of the own session cookie and shows the own flag", async () => {
    const me = vi.spyOn(authService, "me").mockResolvedValue({ account: { ...withFlag(OWN_USER, true), created_at: "x" } });
    const { store, wrapper } = makeWrapper();
    store.set(beginActAsAtom, { user: withFlag(TARGET_USER, false), token: "ACT-TOKEN", session: STATE });
    renderHook(() => useActAsLifecycle(), { wrapper });

    act(() => store.set(endActAsAtom));

    await waitFor(() => expect(store.get(sampleFlagAtom)).toBe(true));
    expect(me.mock.calls).toEqual([[]]);
  });

  it("an end whose /me read fails keeps the flag false and does not break the end", async () => {
    vi.spyOn(authService, "me").mockRejectedValue(new Error("boom"));
    const { store, wrapper } = makeWrapper();
    store.set(beginActAsAtom, { user: withFlag(TARGET_USER, true), token: "ACT-TOKEN", session: STATE });
    renderHook(() => useActAsLifecycle(), { wrapper });

    act(() => store.set(endActAsAtom));

    await waitFor(() => expect(navigateMock).toHaveBeenCalledWith({ to: "/user" }));
    expect(store.get(sampleFlagAtom)).toBe(false);
  });
});
