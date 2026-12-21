// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { QueryClient } from "@tanstack/react-query";
import { atom, createStore } from "jotai";
import { ApiClientError } from "@/lib/api";
import { bootstrapShell, decideShell, refreshMeFeatures } from "@/features/auth/auth.shell";
import { authQueries } from "@/features/auth/auth.queries";
import { enqueueCookieRequest } from "@/features/auth/auth.refresh-lock";
import * as authService from "@/features/auth/auth.service";
import {
  accessTokenAtom,
  clearSessionAtom,
  currentUserAtom,
  setSessionAtom,
} from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

/** Feature flag read straight from the user's `/me` features (the app no longer has a dedicated atom). */
const sampleFlagAtom = atom((get) => (get(currentUserAtom)?.features as Record<string, boolean> | undefined)?.sample_flag === true);

const user = (id: string): AuthUser => ({
  id,
  email: `${id}@example.test`,
  status: "ACTIVE",
  role: "staff",
  permissions: [],
  profile: { first_name: id, last_name: null, photo: null },
});
const tokens = (accessToken: string) => ({ accessToken, refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 });
const newClient = () => new QueryClient({ defaultOptions: { queries: { retry: false } } });

function signedIn(id = "a") {
  const store = createStore();
  store.set(accessTokenAtom, `TOKEN-OF-${id}`);
  store.set(currentUserAtom, user(id));
  return store;
}

/** A /me answer the test releases by hand. */
function heldMe() {
  let resolve: (value: { account: AuthUser }) => void = () => undefined;
  let reject: (error: unknown) => void = () => undefined;
  const promise = new Promise<{ account: AuthUser }>((done, fail) => { resolve = done; reject = fail; });
  const me = vi.spyOn(authService, "me").mockImplementation(() => promise as never);
  return { me, resolve, reject };
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("the shell decision is re-checked right before it is acted on", () => {
  it("an inactive decision whose session was replaced by a login before the redirect is stale: the new session continues", async () => {
    const store = signedIn("a");
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(403, "Account is not active"));
    vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const decision = await decideShell(store as never, newClient());
    // Session A's bootstrap finished with "inactive" and cleared A ...
    expect(decision.outcome).toBe("inactive");
    expect(store.get(currentUserAtom)).toBeNull();
    // ... and a login of session B installs before the route redirects.
    store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
    // The redirect step re-evaluates: B is valid, so there is no `login?notice=inactive`.
    expect(decision.settle()).toBe("ready");
    expect(store.get(currentUserAtom)?.id).toBe("b");
  });

  it("a login that installs right after session A was cleared and before decideShell returns is not mistaken for the session of the decision", async () => {
    const store = signedIn("a");
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(403, "Account is not active"));
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    // Session B is installed in a microtask queued during A's clear: it runs after the bootstrap produced `inactive` for A
    // and before `decideShell` resumes from its await.
    let queued = false;
    const stop = store.sub(currentUserAtom, () => {
      if (store.get(currentUserAtom) === null && !queued) {
        queued = true;
        queueMicrotask(() => store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") }));
      }
    });
    const decision = await decideShell(store as never, newClient());
    stop();

    expect(queued).toBe(true);
    expect(decision.outcome).toBe("inactive");
    expect(store.get(currentUserAtom)?.id).toBe("b");
    // The decision was made for A's signed-out session: B replaced it, so the route continues with B and no login redirect.
    expect(decision.settle()).toBe("ready");
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(logout).not.toHaveBeenCalled();
    expect(store.get(accessTokenAtom)).toBe("TOKEN-OF-b");
  });

  it("an inactive decision is kept when no other session exists at the redirect", async () => {
    const store = signedIn("a");
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Invalid credentials"));
    vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const decision = await decideShell(store as never, newClient());
    expect(decision.settle()).toBe("inactive");
  });

  it("a login decision (no token) is stale too when a session was installed meanwhile, and stays when it was not", async () => {
    const store = createStore();
    vi.spyOn(authService, "refresh").mockRejectedValue(new ApiClientError(401, "no cookie"));
    const decision = await decideShell(store as never, newClient());
    expect(decision.outcome).toBe("login");
    expect(decision.settle()).toBe("login");
    store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
    expect(decision.settle()).toBe("ready");
  });

  it("a ready decision stays ready", async () => {
    const store = signedIn("a");
    vi.spyOn(authService, "me").mockResolvedValue({ account: user("a") } as never);
    const decision = await decideShell(store as never, newClient());
    expect(decision.settle()).toBe("ready");
  });
});

describe("the protected shell bootstrap (/me)", () => {
  it("hydrates the store from /me for the live session", async () => {
    const store = signedIn("a");
    vi.spyOn(authService, "me").mockResolvedValue({ account: user("a-from-me") } as never);
    expect(await bootstrapShell(store as never, newClient())).toBe("ready");
    expect(store.get(currentUserAtom)?.id).toBe("a-from-me");
  });

  it("a /me success that arrives after a new login does not overwrite the newer session", async () => {
    const store = signedIn("a");
    const held = heldMe();
    const result = bootstrapShell(store as never, newClient());
    await vi.waitFor(() => expect(held.me).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
    held.resolve({ account: user("a") });
    // The live session B decides for itself: the shell goes on, and B is untouched.
    expect(await result).toBe("ready");
    expect(store.get(currentUserAtom)?.id).toBe("b");
    expect(store.get(accessTokenAtom)).toBe("TOKEN-OF-b");
  });

  it("a /me failure that arrives after a new login neither clears the newer session nor logs out", async () => {
    const store = signedIn("a");
    const held = heldMe();
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    const result = bootstrapShell(store as never, newClient());
    await vi.waitFor(() => expect(held.me).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
    held.reject(new ApiClientError(401, "Invalid credentials"));
    expect(await result).toBe("ready");
    expect(store.get(currentUserAtom)?.id).toBe("b");
    expect(logout).not.toHaveBeenCalled();
  });

  it("a stale answer when no session is left sends the user to the login page", async () => {
    const store = signedIn("a");
    const held = heldMe();
    const result = bootstrapShell(store as never, newClient());
    await vi.waitFor(() => expect(held.me).toHaveBeenCalledTimes(1));
    store.set(clearSessionAtom);
    held.resolve({ account: user("a") });
    expect(await result).toBe("login");
    expect(store.get(currentUserAtom)).toBeNull();
  });

  it("an inactive account of the live session clears it and logs out once, through the cookie queue", async () => {
    const store = signedIn("a");
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(401, "Invalid credentials"));
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    expect(await bootstrapShell(store as never, newClient())).toBe("inactive");
    expect(store.get(currentUserAtom)).toBeNull();
    await vi.waitFor(() => expect(logout).toHaveBeenCalledTimes(1));
  });

  it("the automatic logout waits for the queue and is skipped when a login replaced the signed-out session first", async () => {
    const store = signedIn("a");
    vi.spyOn(authService, "me").mockRejectedValue(new ApiClientError(403, "Account is not active"));
    const logout = vi.spyOn(authService, "logout").mockResolvedValue({ ok: true });
    // A cookie request that is already running holds the queue.
    let release: () => void = () => undefined;
    const running = enqueueCookieRequest(() => new Promise<void>((done) => { release = done; }));

    expect(await bootstrapShell(store as never, newClient())).toBe("inactive");
    expect(logout).not.toHaveBeenCalled();
    // The user signs in again before the logout's turn.
    store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
    release();
    await running;
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(logout).not.toHaveBeenCalled();
    expect(store.get(currentUserAtom)?.id).toBe("b");
  });
});

// BR5 web side (N6): a feature flag is `features.<name>` of the /me answer, kept on the current user.
describe("a feature flag (N6)", () => {
  type MeAnswer = { account: AuthUser & { created_at: string } };
  const answer = (id: string, flag?: boolean): MeAnswer => ({
    account: { ...user(id), created_at: "x", ...(flag === undefined ? {} : { features: { sample_flag: flag } }) },
  });
  /** One /me request the test answers by hand, in the order it likes. */
  function heldAnswers() {
    const pending: Array<{ resolve: (value: MeAnswer) => void; reject: (error: unknown) => void }> = [];
    const me = vi.spyOn(authService, "me").mockImplementation(
      () => new Promise<MeAnswer>((resolve, reject) => void pending.push({ resolve, reject })) as never,
    );
    return { me, pending };
  }

  describe("hydration and reset", () => {
    it("the bootstrap hydrates the flag from /me", async () => {
      const store = signedIn("a");
      vi.spyOn(authService, "me").mockResolvedValue(answer("a", true) as never);
      await bootstrapShell(store as never, newClient());
      expect(store.get(sampleFlagAtom)).toBe(true);
    });

    it("an answer without features gives false", async () => {
      const store = signedIn("a");
      vi.spyOn(authService, "me").mockResolvedValue(answer("a") as never);
      await bootstrapShell(store as never, newClient());
      expect(store.get(sampleFlagAtom)).toBe(false);
    });

    it("is false before any /me answer, also right after a login", () => {
      const store = signedIn("a");
      expect(store.get(sampleFlagAtom)).toBe(false);
      store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
      expect(store.get(sampleFlagAtom)).toBe(false);
    });

    it("a login replaces a true flag with false until /me answers", async () => {
      const store = signedIn("a");
      vi.spyOn(authService, "me").mockResolvedValue(answer("a", true) as never);
      await bootstrapShell(store as never, newClient());
      store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
      expect(store.get(sampleFlagAtom)).toBe(false);
    });

    it("a login payload never carries the flag in", () => {
      const store = createStore();
      const withFlag = { ...user("b"), features: { sample_flag: true } };
      store.set(setSessionAtom, { user: withFlag, tokens: tokens("TOKEN-OF-b") });
      expect(store.get(sampleFlagAtom)).toBe(false);
    });

    it("a logout clears the flag", async () => {
      const store = signedIn("a");
      vi.spyOn(authService, "me").mockResolvedValue(answer("a", true) as never);
      await bootstrapShell(store as never, newClient());
      store.set(clearSessionAtom);
      expect(store.get(sampleFlagAtom)).toBe(false);
    });
  });

  describe("refreshMeFeatures", () => {
    it("reads /me with the live token, applies the flag, and keeps the other fields of the user", async () => {
      const store = signedIn("a");
      store.set(currentUserAtom, { ...user("a"), permissions: ["item:rm-issuance:read"] });
      const me = vi.spyOn(authService, "me").mockResolvedValue(answer("a", true) as never);
      await refreshMeFeatures(store as never, newClient());
      expect(me.mock.calls).toEqual([["TOKEN-OF-a"]]);
      expect(store.get(sampleFlagAtom)).toBe(true);
      expect(store.get(currentUserAtom)?.permissions).toEqual(["item:rm-issuance:read"]);
    });

    it("keeps the /me cache current, so a later bootstrap does not bring an old flag back", async () => {
      const store = signedIn("a");
      const qc = newClient();
      qc.setQueryData(authQueries.me("TOKEN-OF-a").queryKey, answer("a", true));
      vi.spyOn(authService, "me").mockResolvedValue(answer("a", false) as never);
      await refreshMeFeatures(store as never, qc);
      expect(qc.getQueryData(authQueries.me("TOKEN-OF-a").queryKey)).toEqual(answer("a", false));
      // The bootstrap of the next navigation reads the cache (staleTime static): it must not turn the flag true again.
      await bootstrapShell(store as never, qc);
      expect(store.get(sampleFlagAtom)).toBe(false);
    });

    it("sends no request without a token", async () => {
      const store = createStore();
      const me = vi.spyOn(authService, "me");
      await refreshMeFeatures(store as never, newClient());
      expect(me).not.toHaveBeenCalled();
    });

    it("rejects when /me fails and leaves the flag as it was", async () => {
      const store = signedIn("a");
      vi.spyOn(authService, "me").mockResolvedValueOnce(answer("a", true) as never);
      await refreshMeFeatures(store as never, newClient());
      vi.spyOn(authService, "me").mockRejectedValueOnce(new ApiClientError(500, "boom"));
      await expect(refreshMeFeatures(store as never, newClient())).rejects.toBeInstanceOf(ApiClientError);
      expect(store.get(sampleFlagAtom)).toBe(true);
    });

    it("drops the answer of a session that was replaced meanwhile", async () => {
      const store = signedIn("a");
      const held = heldAnswers();
      const result = refreshMeFeatures(store as never, newClient());
      await vi.waitFor(() => expect(held.pending).toHaveLength(1));
      store.set(clearSessionAtom);
      store.set(setSessionAtom, { user: user("b"), tokens: tokens("TOKEN-OF-b") });
      held.pending[0]?.resolve(answer("a", true));
      await result;
      expect(store.get(currentUserAtom)?.id).toBe("b");
      expect(store.get(sampleFlagAtom)).toBe(false);
    });

    it.each([
      ["A then B", [0, 1]],
      ["B then A", [1, 0]],
    ])(
      "refetch A (started before the mode changed) and refetch B (started after) give B's value when answered %s",
      async (_name, order) => {
        const store = signedIn("a");
        const held = heldAnswers();
        const qc = newClient();
        const a = refreshMeFeatures(store as never, qc); // started while the flag was still off
        await vi.waitFor(() => expect(held.pending).toHaveLength(1));
        const b = refreshMeFeatures(store as never, qc); // started after the mode changed to active
        await vi.waitFor(() => expect(held.pending).toHaveLength(2));
        const values = [true, false];
        for (const index of order) held.pending[index]?.resolve(answer("a", values[index]));
        await Promise.all([a, b]);
        expect(store.get(sampleFlagAtom)).toBe(false);
      },
    );

    it("two refetches answered out of order keep the newer one", async () => {
      const store = signedIn("a");
      const held = heldAnswers();
      const qc = newClient();
      const older = refreshMeFeatures(store as never, qc);
      await vi.waitFor(() => expect(held.pending).toHaveLength(1));
      const newer = refreshMeFeatures(store as never, qc);
      await vi.waitFor(() => expect(held.pending).toHaveLength(2));
      held.pending[1]?.resolve(answer("a", true));
      await newer;
      held.pending[0]?.resolve(answer("a", false));
      await older;
      expect(store.get(sampleFlagAtom)).toBe(true);
    });
  });
});
