// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { createStore } from "jotai";
import { resolveAuthToken } from "@/features/auth/auth.guard";
import * as authService from "@/features/auth/auth.service";
import { dedupRefresh } from "@/features/auth/auth.refresh-lock";
import { currentRefreshSession } from "@/features/auth/auth.refresh-session";
import { accessTokenAtom, beginActAsAtom, clearSessionAtom } from "@/features/auth/auth.store";

const tokensOf = (accessToken: string) => ({ accountId: "a", accessToken, refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 });

afterEach(() => {
  vi.restoreAllMocks();
});

describe("the bootstrap guard on the browser path", () => {
  it("never exposes or applies tokens of another session: a session change while it waits makes it refresh again for the live session", async () => {
    const store = createStore();
    const resolvers: Array<(tokens: ReturnType<typeof tokensOf>) => void> = [];
    const refresh = vi.spyOn(authService, "refresh").mockImplementation(() => new Promise((done) => { resolvers.push(done); }));

    const result = resolveAuthToken(store as never);
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    // The user signed out (the generation moves) while the bootstrap refresh was running.
    store.set(clearSessionAtom);
    resolvers[0]?.(tokensOf("FOR-THE-OLD-SESSION"));
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
    resolvers[1]?.(tokensOf("FOR-THE-LIVE-SESSION"));

    expect(await result).toBe("FOR-THE-LIVE-SESSION");
    expect(store.get(accessTokenAtom)).toBe("FOR-THE-LIVE-SESSION");
    expect(refresh).toHaveBeenCalledTimes(2);
  });

  it("does not join the refresh of another session that is still running, and waits for it", async () => {
    const store = createStore();
    const resolvers: Array<(tokens: ReturnType<typeof tokensOf>) => void> = [];
    const refresh = vi.spyOn(authService, "refresh").mockImplementation(() => new Promise((done) => { resolvers.push(done); }));

    // A request of the earlier session is refreshing when the user signs out; the guard then bootstraps the new session.
    const earlier = dedupRefresh(() => authService.refresh(), currentRefreshSession(store)).catch((error: unknown) => error);
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    const result = resolveAuthToken(store as never);
    // Serialized: the guard has not sent its own request while the earlier one runs.
    expect(refresh).toHaveBeenCalledTimes(1);

    resolvers[0]?.(tokensOf("EARLIER-SESSION"));
    await earlier;
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
    resolvers[1]?.(tokensOf("BOOTSTRAPPED"));
    expect(await result).toBe("BOOTSTRAPPED");
    expect(store.get(accessTokenAtom)).toBe("BOOTSTRAPPED");
  });

  it("never falls back to a refreshed token: the session ends right after the token is applied and before the guard resumes, and the answer is null", async () => {
    const store = createStore();
    const refresh = vi.spyOn(authService, "refresh").mockResolvedValue(tokensOf("TOKEN-JUST-APPLIED"));
    // The subscriber runs synchronously inside the write that applies the token, so the session is gone before the guard
    // resumes from its await. A guard that fell back to the refreshed token would return it here.
    const applied: string[] = [];
    const unsubscribe = store.sub(accessTokenAtom, () => {
      const token = store.get(accessTokenAtom);
      if (token === "TOKEN-JUST-APPLIED") {
        applied.push(token);
        store.set(clearSessionAtom);
      }
    });
    expect(await resolveAuthToken(store as never)).toBeNull();
    unsubscribe();
    expect(applied).toEqual(["TOKEN-JUST-APPLIED"]);
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(store.get(accessTokenAtom)).toBeNull();
  });

  it("when the session keeps changing and nothing is left, the answer is null", async () => {
    const store = createStore();
    const resolvers: Array<(tokens: ReturnType<typeof tokensOf>) => void> = [];
    const refresh = vi.spyOn(authService, "refresh").mockImplementation(() => new Promise((done) => { resolvers.push(done); }));
    const result = resolveAuthToken(store as never);
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    resolvers[0]?.(tokensOf("TOKEN-OF-THE-FIRST-SESSION"));
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
    store.set(clearSessionAtom);
    resolvers[1]?.(tokensOf("TOKEN-OF-THE-SECOND-SESSION"));
    expect(await result).toBeNull();
    expect(store.get(accessTokenAtom)).toBeNull();
  });

  it("a refresh failure of a session that was replaced does not read as an unauthenticated guard for the live one", async () => {
    const store = createStore();
    const resolvers: Array<{ resolve: (tokens: ReturnType<typeof tokensOf>) => void; reject: (error: unknown) => void }> = [];
    const refresh = vi.spyOn(authService, "refresh").mockImplementation(() => new Promise((resolve, reject) => { resolvers.push({ resolve, reject }); }));
    const result = resolveAuthToken(store as never);
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    resolvers[0]?.reject(new Error("401 for the old session"));
    // The old failure is stale, so the guard refreshes again for the live session and answers with that one.
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
    resolvers[1]?.resolve(tokensOf("LIVE"));
    expect(await result).toBe("LIVE");
  });

  it("keeps the standard behavior: an unchanged session gets its token from one refresh", async () => {
    const store = createStore();
    const refresh = vi.spyOn(authService, "refresh").mockResolvedValue(tokensOf("OK"));
    expect(await resolveAuthToken(store as never)).toBe("OK");
    expect(store.get(accessTokenAtom)).toBe("OK");
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  const ACT_AS = {
    user: { id: "t1", email: "t@example.test", status: "ACTIVE" as const, role: "staff", permissions: [], profile: { first_name: "T", last_name: null, photo: null } },
    token: "ACT-AS-TOKEN",
    session: { target: { id: "t1", email: "t@example.test", name: "T" }, started_at: new Date(), expires_at: new Date() },
  };

  it("during an active act-as session the effective token is the act-as token, with no refresh", async () => {
    const store = createStore();
    store.set(accessTokenAtom, "OWN");
    store.set(beginActAsAtom, ACT_AS);
    const refresh = vi.spyOn(authService, "refresh");
    expect(await resolveAuthToken(store as never)).toBe("ACT-AS-TOKEN");
    expect(refresh).not.toHaveBeenCalled();
  });

  it("an act-as session that starts while the bootstrap refresh runs: the guard returns the act-as token, never the refreshed own token", async () => {
    const store = createStore();
    const resolvers: Array<(tokens: ReturnType<typeof tokensOf>) => void> = [];
    const refresh = vi.spyOn(authService, "refresh").mockImplementation(() => new Promise((done) => { resolvers.push(done); }));
    const result = resolveAuthToken(store as never);
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    store.set(accessTokenAtom, "OWN");
    store.set(beginActAsAtom, ACT_AS);
    resolvers[0]?.(tokensOf("OWN-REFRESHED"));
    // The first refresh is stale; the guard starts over for the act-as session and returns its effective token.
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
    resolvers[1]?.(tokensOf("OWN-REFRESHED-AGAIN"));
    expect(await result).toBe("ACT-AS-TOKEN");
  });

  it("a token already in memory is returned without any refresh", async () => {
    const store = createStore();
    store.set(accessTokenAtom, "IN-MEMORY");
    const refresh = vi.spyOn(authService, "refresh");
    expect(await resolveAuthToken(store as never)).toBe("IN-MEMORY");
    expect(refresh).not.toHaveBeenCalled();
  });
});
