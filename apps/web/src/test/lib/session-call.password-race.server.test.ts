// Review round 1 (retro sp-r1-r1-s2-F1, s4-F1, s6-F1), plan decision D-R1: a 401 for an ID that is gone, replaced, ended by a
// password change, or ended for an unknown reason never clears the cookie. The cookie jar below stands for the browser: the
// last write or clear wins, as it does when two responses arrive in the other order than the server made them.
import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { changePasswordAsSession, callAsSession, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";
import { guardSession } from "@/lib/session-guard.server";
import { createSessionStore, sessionEndedError, type SessionData } from "@/lib/session.server";
import { createFakeRedis } from "./session.fixtures";

const START = 1_800_000_000_000;
const DAY = 86_400;

const baseSession = (): SessionData => ({
  accountId: "acc-1",
  accessToken: "OLD-ACCESS",
  refreshToken: "OLD-REFRESH",
  accessExpiresAt: START + 600_000,
  refreshExpiresAt: START + 7 * DAY * 1000,
});

const newSessionAnswer = {
  user: { id: "acc-1" },
  accessToken: "NEW-ACCESS-SECRET",
  refreshToken: "NEW-REFRESH-SECRET",
  accessTokenExpiresIn: 900,
  refreshTokenExpiresIn: 7 * DAY,
  sessionExpiresIn: 90 * DAY,
};

const passwordBody = { current_password: "old", new_password: "New-Pass-1!", confirm_password: "New-Pass-1!" } as never;

async function setup() {
  const clock = { t: START };
  const redis = createFakeRedis(() => clock.t);
  const store = createSessionStore(redis, { now: () => clock.t, lockWaitMs: 1 });
  const session = baseSession();
  const sessionId = await store.create(session);
  const jar: { cookie: string | undefined } = { cookie: sessionId };
  const cookies = {
    write: vi.fn((id: string) => {
      jar.cookie = id;
    }),
    clear: vi.fn(() => {
      jar.cookie = undefined;
    }),
  };
  const call = vi.fn();
  // No `refresh`: a 401 of the API goes straight to the failure rules, as the answer of a call that cannot refresh.
  const deps: SessionCallDeps = { api: { call, callRaw: vi.fn() } as never, store, cookies, now: () => clock.t };
  const ctx: SessionCallContext = { sessionId, session, clientIp: "203.0.113.7", clientUserAgent: "UA" };
  return { clock, store, call, cookies, jar, deps, ctx, sessionId };
}

describe("a 401 that arrives after the new cookie never removes it (D-R1)", () => {
  it("a parallel request that the API refused with SESSION_PASSWORD_CHANGED leaves the new cookie in place (s2-F1)", async () => {
    const { deps, ctx, call, jar, cookies, sessionId } = await setup();
    let releaseHeld: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      releaseHeld = resolve;
    });
    call.mockImplementation(async (path: string) => {
      if (path === "/api/app/me/password") return newSessionAnswer;
      // The API revoked the family before the BFF stored the new session: this answer is held until the browser has the new cookie.
      await held;
      throw new ApiClientError(401, "Password changed", { code: "SESSION_PASSWORD_CHANGED" });
    });

    const parallel = callAsSession(deps, ctx, "/api/app/me", "get", {});
    await changePasswordAsSession(deps, ctx, passwordBody);
    const newCookie = jar.cookie;
    expect(newCookie).not.toBe(sessionId);
    releaseHeld();
    const result = await parallel;

    expect(result).toMatchObject({ ok: false, status: 401, body: { code: "SESSION_PASSWORD_CHANGED" } });
    expect(cookies.clear).not.toHaveBeenCalled();
    expect(jar.cookie).toBe(newCookie);
    expect(await deps.store.read(newCookie ?? "")).toMatchObject({ refreshToken: "NEW-REFRESH-SECRET" });
  });

  it("an old ID that the marker no longer covers (16 s later) answers 401 SESSION_ENDED, and the guard keeps the cookie (s4-F1, s6-F1)", async () => {
    const { clock, deps, ctx, call, store, jar, sessionId } = await setup();
    call.mockResolvedValueOnce(newSessionAnswer);
    await changePasswordAsSession(deps, ctx, passwordBody);
    const newCookie = jar.cookie;
    // Inside the 15 s window the marker names the cause.
    expect(await sessionEndedError(store, sessionId)).toMatchObject({ code: "SESSION_REPLACED" });

    clock.t += 16_000;
    const ended = await sessionEndedError(store, sessionId);
    const clearCookie = vi.fn(() => {
      jar.cookie = undefined;
    });
    const outcome = await guardSession({
      resolve: async () => {
        throw ended;
      },
      clearCookie,
      setNoStore: () => undefined,
    }).catch((response: Response) => response);

    expect(ended).toMatchObject({ status: 401, code: "SESSION_ENDED" });
    expect((outcome as Response).status).toBe(401);
    expect(clearCookie).not.toHaveBeenCalled();
    expect(jar.cookie).toBe(newCookie);
  });
});
