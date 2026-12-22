// Logout with a push subscription (BR40, AC60 BFF part, AC61, AC76). The fake API answers, fails, or never answers.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ApiClient } from "@/lib/api.server";
import { createSessionStore, type SessionData } from "@/lib/session.server";
import { signOut, type AuthSessionDeps } from "@/features/auth/auth-session.server";
import { createFakeRedis } from "../lib/session.fixtures";

const NOW = 1_800_000_000_000;
const HASH = "d395ac524dac9139c469d2b782e9933fe7574b117a28ba61bf44291640ce27ce";
const PUSH_PATH = "/api/app/me/push/subscriptions/{endpoint_hash}";

type Call = { path: string; method: string; accessToken?: string; params?: unknown; body?: unknown };
type Handler = (call: Call) => unknown;

function setup(handler: Handler = () => ({})) {
  const ops: string[] = [];
  const calls: Call[] = [];
  const redis = createFakeRedis(() => NOW);
  const realDel = redis.del.bind(redis);
  redis.del = async (key: string) => {
    ops.push(`redis.del:${key.includes("lock") ? "lock" : "session"}`);
    return realDel(key);
  };
  const store = createSessionStore(redis, { now: () => NOW, lockWaitMs: 1 });
  const api = {
    call: vi.fn(async (path: string, method: string, options: Omit<Call, "path" | "method">) => {
      const call: Call = { path, method, accessToken: options.accessToken, params: options.params, body: options.body };
      calls.push(call);
      ops.push(`api:${method} ${path}`);
      return handler(call);
    }),
  } as unknown as ApiClient;
  let cookie: string | undefined;
  const cookies = {
    read: () => cookie,
    write: vi.fn(),
    clear: vi.fn(() => {
      ops.push("cookie.clear");
      cookie = undefined;
    }),
  };
  const warn = vi.fn();
  const deps: AuthSessionDeps = { store, api, cookies, clientIp: "203.0.113.9", now: () => NOW, warn };
  return { deps, ops, calls, store, cookies, warn, setCookie: (v: string) => (cookie = v) };
}

const sessionOf = (over: Partial<SessionData> = {}): SessionData => ({
  accountId: "acc-1",
  accessToken: "OWN-ACCESS-SECRET",
  refreshToken: "REFRESH-TOKEN-SECRET",
  accessExpiresAt: NOW + 900_000,
  refreshExpiresAt: NOW + 604_800_000,
  ...over,
});

const LOGOUT_AND_CLEANUP = ["api:post /api/auth/logout", "redis.del:session", "cookie.clear"];

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("signOut with push_endpoint_hash (AC60 BFF part)", () => {
  it("deletes the subscription with the own token before it revokes the family", async () => {
    const { deps, ops, calls, store, setCookie } = setup();
    setCookie(await store.create(sessionOf()));
    ops.length = 0;

    await signOut(deps, { pushEndpointHash: HASH });

    expect(ops).toEqual([`api:delete ${PUSH_PATH}`, ...LOGOUT_AND_CLEANUP]);
    expect(calls[0]).toEqual({
      path: PUSH_PATH,
      method: "delete",
      accessToken: "OWN-ACCESS-SECRET",
      params: { endpoint_hash: HASH },
      body: undefined,
    });
  });

  it("never sends the act-as token to the push route, and ends act-as first", async () => {
    const { deps, ops, calls, store, setCookie } = setup();
    const actAs = { accessToken: "ACT-AS-SECRET", accessExpiresAt: NOW + 300_000, targetAccountId: "acc-2" };
    setCookie(await store.create(sessionOf({ actAs })));
    ops.length = 0;

    await signOut(deps, { pushEndpointHash: HASH });

    expect(ops).toEqual(["api:delete /api/app/me/act-as/session", `api:delete ${PUSH_PATH}`, ...LOGOUT_AND_CLEANUP]);
    const push = calls.find((c) => c.path === PUSH_PATH);
    expect(push?.accessToken).toBe("OWN-ACCESS-SECRET");
    expect(JSON.stringify(push)).not.toContain("ACT-AS-SECRET");
  });
});

describe("signOut without a usable hash (AC76)", () => {
  it.each([
    ["no hash", undefined],
    ["an empty hash", ""],
    ["a hash with the wrong shape", "../../auth/logout"],
    ["an upper-case hash", HASH.toUpperCase()],
  ])("makes no push call for %s and still revokes, destroys, and clears", async (_name, hash) => {
    const { deps, ops, calls, store, setCookie } = setup();
    setCookie(await store.create(sessionOf()));
    ops.length = 0;

    await signOut(deps, hash === undefined ? undefined : { pushEndpointHash: hash });

    expect(ops).toEqual(LOGOUT_AND_CLEANUP);
    expect(calls.some((c) => c.path === PUSH_PATH)).toBe(false);
  });
});

describe("signOut when the push call fails (AC61, AC76)", () => {
  it("still revokes, destroys the Redis session, and clears the cookie after a 404", async () => {
    const { deps, ops, store, setCookie } = setup((call) => {
      if (call.path === PUSH_PATH) throw new ApiClientError(404, "Not found");
      return {};
    });
    setCookie(await store.create(sessionOf()));
    ops.length = 0;

    await signOut(deps, { pushEndpointHash: HASH });

    expect(ops).toEqual([`api:delete ${PUSH_PATH}`, ...LOGOUT_AND_CLEANUP]);
  });

  it("still logs out after a 500 and writes no warning that holds the hash", async () => {
    const { deps, ops, store, warn, setCookie } = setup((call) => {
      if (call.path === PUSH_PATH) throw new ApiClientError(500, "boom");
      return {};
    });
    setCookie(await store.create(sessionOf()));
    ops.length = 0;

    await signOut(deps, { pushEndpointHash: HASH });

    expect(ops).toEqual([`api:delete ${PUSH_PATH}`, ...LOGOUT_AND_CLEANUP]);
    expect(JSON.stringify(warn.mock.calls)).not.toContain(HASH);
  });

  it("aborts at 2 seconds when the API never answers, then revokes and clears (fake API that never answers)", async () => {
    const { deps, ops, store, cookies, setCookie } = setup((call) =>
      call.path === PUSH_PATH ? new Promise(() => undefined) : {},
    );
    const id = await store.create(sessionOf());
    setCookie(id);
    ops.length = 0;

    let done = false;
    const pending = signOut(deps, { pushEndpointHash: HASH }).then(() => {
      done = true;
    });

    await vi.advanceTimersByTimeAsync(1_999);
    expect(done).toBe(false);
    expect(ops).toEqual([`api:delete ${PUSH_PATH}`]);

    await vi.advanceTimersByTimeAsync(1);
    await pending;

    expect(done).toBe(true);
    expect(ops).toEqual([`api:delete ${PUSH_PATH}`, ...LOGOUT_AND_CLEANUP]);
    expect(cookies.clear).toHaveBeenCalledTimes(1);
    expect(await store.read(id)).toBeNull();
  });

  it("does not wait for the timer when the API answers at once", async () => {
    const { deps, ops, store, setCookie } = setup();
    setCookie(await store.create(sessionOf()));
    ops.length = 0;

    await signOut(deps, { pushEndpointHash: HASH });

    expect(ops).toEqual([`api:delete ${PUSH_PATH}`, ...LOGOUT_AND_CLEANUP]);
    expect(vi.getTimerCount()).toBe(0);
  });
});
