import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ResponseRefreshDTO } from "@/features/auth/auth.schema";
import type * as Lock from "@/features/auth/auth.refresh-lock";

// The browser path: the queue is active.
vi.mock("@/lib/ssr", () => ({ isServer: false, forwardedCookieHeader: () => null }));

// The queue is module state: every test gets a fresh module, so an unfinished refresh of one test never blocks the next.
let lock: typeof Lock;
beforeEach(async () => {
  vi.resetModules();
  lock = await import("@/features/auth/auth.refresh-lock");
});

const tokensOf = (accessToken: string): ResponseRefreshDTO => ({ accountId: "a", accessToken, refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 });

function deferred() {
  let resolve: (value: ResponseRefreshDTO) => void = () => undefined;
  let reject: (error: unknown) => void = () => undefined;
  const promise = new Promise<ResponseRefreshDTO>((done, fail) => { resolve = done; reject = fail; });
  return { promise, resolve, reject };
}

/** A session whose liveness the test controls. */
function sessionOf(key: string) {
  const state = { current: true };
  const session: Lock.RefreshSession = { key, isCurrent: () => state.current };
  return { session, end: () => { state.current = false; } };
}

describe("dedupRefresh in the browser", () => {
  it("shares one refresh between callers of the same session", async () => {
    const pending = deferred();
    const run = vi.fn(() => pending.promise);
    const a = sessionOf("1|");
    const first = lock.dedupRefresh(run, a.session);
    const second = lock.dedupRefresh(run, a.session);
    await vi.waitFor(() => expect(run).toHaveBeenCalledTimes(1));
    pending.resolve(tokensOf("A"));
    expect(await first).toEqual(tokensOf("A"));
    expect(await second).toEqual(tokensOf("A"));
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("never runs two sessions' refreshes at once: the second waits for the first and sends its own request afterwards", async () => {
    const first = deferred();
    const second = deferred();
    const order: string[] = [];
    const runA = vi.fn(() => { order.push("A start"); return first.promise.finally(() => order.push("A end")); });
    const runB = vi.fn(() => { order.push("B start"); return second.promise.finally(() => order.push("B end")); });
    const a = sessionOf("1|");
    const b = sessionOf("2|");
    const resultA = lock.dedupRefresh(runA, a.session).catch((error: unknown) => error);
    await vi.waitFor(() => expect(runA).toHaveBeenCalledTimes(1));
    a.end(); // the user signed out; session B is the live one
    const resultB = lock.dedupRefresh(runB, b.session);
    expect(runB).not.toHaveBeenCalled();

    first.resolve(tokensOf("PREVIOUS"));
    // The old session never receives its tokens: they would be applied to a session that is gone.
    expect(await resultA).toBeInstanceOf(lock.StaleRefreshSessionError);
    await vi.waitFor(() => expect(runB).toHaveBeenCalledTimes(1));
    second.resolve(tokensOf("NEXT"));
    expect(await resultB).toEqual(tokensOf("NEXT"));
    expect(order).toEqual(["A start", "A end", "B start", "B end"]);
  });

  it("a caller whose session ended while it waited never sends a request", async () => {
    const first = deferred();
    const runA = vi.fn(() => first.promise);
    const runB = vi.fn(async () => tokensOf("NEVER"));
    const a = sessionOf("1|");
    const b = sessionOf("2|");
    const resultA = lock.dedupRefresh(runA, a.session);
    await vi.waitFor(() => expect(runA).toHaveBeenCalledTimes(1));
    const resultB = lock.dedupRefresh(runB, b.session).catch((error: unknown) => error);
    b.end();
    first.resolve(tokensOf("A"));
    await resultA;
    expect(await resultB).toBeInstanceOf(lock.StaleRefreshSessionError);
    expect(runB).not.toHaveBeenCalled();
  });

  it("a rejection of a refresh whose session has ended becomes a stale error, for every kind of failure", async () => {
    for (const failure of [new Error("boom"), Object.assign(new Error("rate limited"), { status: 429 })]) {
      vi.resetModules();
      const fresh = await import("@/features/auth/auth.refresh-lock");
      const failing = deferred();
      const a = sessionOf("1|");
      const result = fresh.dedupRefresh(() => failing.promise, a.session).catch((error: unknown) => error);
      await Promise.resolve();
      a.end();
      failing.reject(failure);
      expect(await result).toBeInstanceOf(fresh.StaleRefreshSessionError);
    }
  });

  it("a rejection for a session that is still live reaches its caller unchanged", async () => {
    const failing = deferred();
    const a = sessionOf("1|");
    const result = lock.dedupRefresh(() => failing.promise, a.session).catch((error: unknown) => error);
    const failure = new Error("invalid refresh cookie");
    failing.reject(failure);
    expect(await result).toBe(failure);
  });

  it("a queued cookie request bound to a session is skipped when that session has been replaced at its turn", async () => {
    const first = deferred();
    const a = sessionOf("1|");
    const running = lock.enqueueCookieRequest(() => first.promise);
    const logout = vi.fn(async () => "bye");
    const bound = lock.enqueueCookieRequest(logout, a.session).catch((error: unknown) => error);
    a.end();
    first.resolve(tokensOf("X"));
    await running;
    expect(await bound).toBeInstanceOf(lock.StaleRefreshSessionError);
    expect(logout).not.toHaveBeenCalled();
  });

  it("a failed refresh does not block the queue", async () => {
    const failing = deferred();
    const runA = vi.fn(() => failing.promise);
    const a = sessionOf("1|");
    const b = sessionOf("2|");
    const resultA = lock.dedupRefresh(runA, a.session).catch((error: unknown) => error);
    await vi.waitFor(() => expect(runA).toHaveBeenCalledTimes(1));
    const resultB = lock.dedupRefresh(async () => tokensOf("B"), b.session);
    failing.reject(new Error("boom"));
    expect(await resultA).toBeInstanceOf(Error);
    expect(await resultB).toEqual(tokensOf("B"));
  });

  it("an older refresh that settles late does not clear the slot of the newer session", async () => {
    const previous = deferred();
    const next = deferred();
    const runPrevious = vi.fn(() => previous.promise);
    const runNext = vi.fn(() => next.promise);
    const a = sessionOf("1|");
    const b = sessionOf("2|");
    const first = lock.dedupRefresh(runPrevious, a.session).catch(() => undefined);
    await vi.waitFor(() => expect(runPrevious).toHaveBeenCalledTimes(1));
    a.end();
    const second = lock.dedupRefresh(runNext, b.session);
    previous.resolve(tokensOf("PREVIOUS"));
    await first;
    await vi.waitFor(() => expect(runNext).toHaveBeenCalledTimes(1));
    // The newer session's refresh is running: a further caller of that session joins it.
    const extra = vi.fn(async () => tokensOf("EXTRA"));
    const third = lock.dedupRefresh(extra, b.session);
    next.resolve(tokensOf("NEXT"));
    expect(await third).toEqual(tokensOf("NEXT"));
    expect(await second).toEqual(tokensOf("NEXT"));
    expect(extra).not.toHaveBeenCalled();
  });
});

describe("enqueueCookieRequest (login, logout and refresh share one order in the tab)", () => {
  it("runs login, refresh and logout one after another in the order they were made", async () => {
    const login = deferred();
    const refresh = deferred();
    const order: string[] = [];
    const a = sessionOf("1|");
    const runLogin = vi.fn(() => { order.push("login start"); return login.promise.finally(() => order.push("login end")); });
    const runRefresh = vi.fn(() => { order.push("refresh start"); return refresh.promise.finally(() => order.push("refresh end")); });
    const runLogout = vi.fn(async () => { order.push("logout start"); order.push("logout end"); return "bye"; });

    const loginResult = lock.enqueueCookieRequest(runLogin);
    const refreshResult = lock.dedupRefresh(runRefresh, a.session);
    const logoutResult = lock.enqueueCookieRequest(runLogout);
    await vi.waitFor(() => expect(runLogin).toHaveBeenCalledTimes(1));
    // Nothing queued later starts before the earlier request has settled.
    expect(runRefresh).not.toHaveBeenCalled();
    expect(runLogout).not.toHaveBeenCalled();

    login.resolve(tokensOf("LOGIN"));
    await loginResult;
    await vi.waitFor(() => expect(runRefresh).toHaveBeenCalledTimes(1));
    expect(runLogout).not.toHaveBeenCalled();
    refresh.resolve(tokensOf("REFRESH"));
    await refreshResult;
    expect(await logoutResult).toBe("bye");
    expect(order).toEqual(["login start", "login end", "refresh start", "refresh end", "logout start", "logout end"]);
  });

  it("a failed login reaches only its caller and does not block the next cookie request", async () => {
    const failing = deferred();
    const runLogin = vi.fn(() => failing.promise);
    const loginResult = lock.enqueueCookieRequest(runLogin).catch((error: unknown) => error);
    const logoutResult = lock.enqueueCookieRequest(async () => "bye");
    await vi.waitFor(() => expect(runLogin).toHaveBeenCalledTimes(1));
    failing.reject(new Error("wrong password"));
    expect(await loginResult).toBeInstanceOf(Error);
    expect(await logoutResult).toBe("bye");
  });
});

describe("refreshForCurrentSession", () => {
  it("applies the tokens in the step of the last session check, and never for a stale session", async () => {
    const a = sessionOf("1|");
    const b = sessionOf("2|");
    let live = a;
    const first = deferred();
    const run = vi.fn()
      .mockImplementationOnce(() => first.promise)
      .mockImplementationOnce(async () => tokensOf("FOR-B"));
    const applied: string[] = [];
    const result = lock.refreshForCurrentSession(run, () => live.session, (tokens) => { applied.push(tokens.accessToken); });
    await vi.waitFor(() => expect(run).toHaveBeenCalledTimes(1));
    a.end();
    live = b;
    first.resolve(tokensOf("FOR-A"));
    await result;
    expect(applied).toEqual(["FOR-B"]);
  });

  it("starts over once for the session that is current when the first one went stale", async () => {
    const first = deferred();
    const a = sessionOf("1|");
    const b = sessionOf("2|");
    let live = a;
    const run = vi.fn()
      .mockImplementationOnce(() => first.promise)
      .mockImplementationOnce(async () => tokensOf("FOR-B"));
    const result = lock.refreshForCurrentSession(run, () => live.session);
    await vi.waitFor(() => expect(run).toHaveBeenCalledTimes(1));
    a.end();
    live = b;
    first.resolve(tokensOf("FOR-A"));
    expect(await result).toEqual(tokensOf("FOR-B"));
    expect(run).toHaveBeenCalledTimes(2);
  });

  it("gives up with a stale error when the session keeps changing", async () => {
    const first = deferred();
    const second = deferred();
    const a = sessionOf("1|");
    const b = sessionOf("2|");
    const c = sessionOf("3|");
    const sessions = [a, b, c];
    let index = 0;
    const run = vi.fn().mockImplementationOnce(() => first.promise).mockImplementationOnce(() => second.promise);
    const result = lock.refreshForCurrentSession(run, () => sessions[Math.min(index, 2)]!.session).catch((error: unknown) => error);
    await vi.waitFor(() => expect(run).toHaveBeenCalledTimes(1));
    a.end(); index = 1;
    first.resolve(tokensOf("FOR-A"));
    await vi.waitFor(() => expect(run).toHaveBeenCalledTimes(2));
    b.end(); index = 2;
    second.resolve(tokensOf("FOR-B"));
    expect(await result).toBeInstanceOf(lock.StaleRefreshSessionError);
  });
});
