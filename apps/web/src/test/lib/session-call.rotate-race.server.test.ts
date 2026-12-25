// Review round 1 (retro sp-r1-r1-s2-F2, s2-F3, s5-F3): the rotation of the ID after an act-as start. It must take the tokens
// that Redis holds, answer a replaced session as a value, and count the cookie `Max-Age` after the lock wait.
import { describe, expect, it, vi } from "vitest";
import { openActAs, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";
import { createSessionStore, type SessionData, type SessionTokens } from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

const START = 1_800_000_000_000;
const WEEK_MS = 7 * 24 * 3_600_000;

const storedSession = (over: Partial<SessionData> = {}): SessionData => ({
  accountId: "acc-1",
  accessToken: "access-1",
  refreshToken: "refresh-1",
  accessExpiresAt: START + 5_000,
  refreshExpiresAt: START + WEEK_MS,
  ...over,
});

const refreshed: SessionTokens = {
  accessToken: "access-2",
  refreshToken: "refresh-2",
  accessExpiresAt: START + 900_000,
  refreshExpiresAt: START + WEEK_MS,
};

const actAsAnswer = {
  tokens: { accessToken: "ACT-AS-TOKEN", accessTokenExpiresIn: 900 },
  target: { id: "target-1", email: "t@example.test", name: "Target" },
  started_at: "2026-12-24T00:00:00Z",
  expires_at: "2026-12-24T01:00:00Z",
};

async function setup(over: Partial<SessionData> = {}) {
  const clock = { t: START };
  const store = createSessionStore(createFakeRedis(() => clock.t), { now: () => clock.t, lockWaitMs: 1 });
  const session = storedSession(over);
  const sessionId = await store.create(session);
  const call = vi.fn();
  const cookies = { write: vi.fn(), clear: vi.fn() };
  const deps: SessionCallDeps = { api: { call, callRaw: vi.fn() } as never, store, cookies, now: () => clock.t };
  // The context holds the copy of the request start: it still has refresh-1.
  const ctx: SessionCallContext = { sessionId, session, clientIp: "203.0.113.7" };
  const tick = () => new Promise((resolve) => setTimeout(resolve, 10));
  return { clock, store, call, cookies, deps, ctx, sessionId, tick };
}

describe("openActAs rotation (retro s2-F2, s2-F3, s5-F3)", () => {
  it("stores the tokens of a refresh that finished during the API call, not the copy of the request start (s5-F3)", async () => {
    const { deps, ctx, call, store, sessionId, cookies } = await setup();
    call.mockImplementationOnce(async () => {
      await store.withFreshTokens(sessionId, async () => refreshed);
      return actAsAnswer;
    });

    const result = await openActAs(deps, ctx, { kind: "start", targetAccountId: "target-1" });

    expect(result).toMatchObject({ ok: true });
    const [newId] = cookies.write.mock.calls[0] as [string, number];
    expect(newId).not.toBe(sessionId);
    const moved = await store.read(newId);
    expect(moved?.refreshToken).toBe("refresh-2");
    expect(moved?.accessToken).toBe("access-2");
    expect(moved?.actAs?.targetAccountId).toBe("target-1");
  });

  it("answers a session that a password change replaced as a failure value with the origin code (s2-F2)", async () => {
    const { deps, ctx, call, store, sessionId, cookies } = await setup();
    call.mockImplementationOnce(async () => {
      // The password change replaced the session between the API success and the rotation.
      await store.replace(sessionId, storedSession({ accessToken: "access-new", refreshToken: "refresh-new" }));
      return actAsAnswer;
    });

    const result = await openActAs(deps, ctx, { kind: "start", targetAccountId: "target-1" });

    expect(result).toMatchObject({ ok: false, status: 401, body: { code: "SESSION_REPLACED" } });
    expect(cookies.write).not.toHaveBeenCalled();
    expect(cookies.clear).not.toHaveBeenCalled();
  });

  it("counts the cookie Max-Age from the time after the lock wait (s2-F3)", async () => {
    const { clock, deps, ctx, call, store, sessionId, cookies, tick } = await setup({ sessionExpiresAt: START + 100_000 });
    call.mockResolvedValueOnce(actAsAnswer);
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    // A refresh holds the lock, so the rotation waits.
    const refreshing = store.withFreshTokens(sessionId, async () => {
      await gate;
      return refreshed;
    });
    await tick();
    const opening = openActAs(deps, ctx, { kind: "start", targetAccountId: "target-1" });
    await tick();

    clock.t += 5_000;
    release();
    await refreshing;
    await opening;

    // 100 s to the absolute end at the start, 95 s after the 5 s wait.
    expect(cookies.write.mock.calls[0]?.[1]).toBe(95);
  });
});
