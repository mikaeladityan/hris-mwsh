// T47: the BFF locks a session of a flagged account to the change-password step (BR54 item 6, AC114, AB33).
// The API stays the authority; the BFF is the second layer. Real session store on a fake Redis, fake API client.
import { describe, expect, it, vi } from "vitest";
import { signIn, type AuthSessionDeps } from "@/features/auth/auth-session.server";
import { callAsSession, callRawAsSession, type SessionCallContext, type SessionCallDeps } from "@/lib/session-call.server";
import { createSessionStore, type SessionData } from "@/lib/session.server";
import { createFakeRedis } from "../lib/session.fixtures";

const NOW = 1_000_000;
const baseSession = (extra: Partial<SessionData> = {}): SessionData => ({
  accountId: "22222222-2222-4222-8222-222222222222",
  accessToken: "own-access-token",
  refreshToken: "refresh-token",
  accessExpiresAt: NOW + 600_000,
  refreshExpiresAt: NOW + 3_600_000,
  ...extra,
});

async function setup(extra: Partial<SessionData> = {}) {
  const redis = createFakeRedis(() => NOW);
  const store = createSessionStore(redis, { now: () => NOW });
  const session = baseSession(extra);
  const sessionId = await store.create(session);
  const call = vi.fn();
  const callRaw = vi.fn();
  const cookies = { write: vi.fn(), clear: vi.fn() };
  const deps: SessionCallDeps = { api: { call } as never, store, cookies, now: () => NOW };
  const ctx: SessionCallContext = { sessionId, session, clientIp: "203.0.113.7" };
  return { store, call, callRaw, cookies, deps, ctx, sessionId };
}

const REFUSED = { ok: false, status: 403, message: "Ganti kata sandi dahulu sebelum memakai fitur lain.", body: { code: "PASSWORD_CHANGE_REQUIRED" } };

describe("callAsSession: a flagged session (BR54 item 6)", () => {
  it("AC114 BFF: refuses a server function of another feature and sends no API request", async () => {
    const { deps, ctx, call } = await setup({ mustChangePassword: true });
    expect(await callAsSession(deps, ctx, "/api/app/employee/employees", "get", {})).toEqual(REFUSED);
    expect(await callAsSession(deps, ctx, "/api/app/users", "get", {})).toEqual(REFUSED);
    expect(call).not.toHaveBeenCalled();
  });

  it("AB33 BFF: refuses the right path with the wrong method (a write to the own profile)", async () => {
    const { deps, ctx, call } = await setup({ mustChangePassword: true });
    expect(await callAsSession(deps, ctx, "/api/app/me", "patch", { body: {} })).toEqual(REFUSED);
    expect(call).not.toHaveBeenCalled();
  });

  it("lets the allowlist through: change password, own profile, and own permissions", async () => {
    const { deps, ctx, call } = await setup({ mustChangePassword: true });
    call.mockResolvedValue({});
    await callAsSession(deps, ctx, "/api/app/me", "get", {});
    await callAsSession(deps, ctx, "/api/auth/me", "get", {});
    await callAsSession(deps, ctx, "/api/app/me/password", "patch", { body: { current_password: "a", new_password: "b" } });
    expect(call.mock.calls.map((args) => `${String(args[1])} ${String(args[0])}`)).toEqual([
      "get /api/app/me",
      "get /api/auth/me",
      "patch /api/app/me/password",
    ]);
  });

  it("a successful password change clears the flag in Redis and rotates the session ID", async () => {
    const { deps, ctx, call, store, cookies, sessionId } = await setup({ mustChangePassword: true });
    call.mockResolvedValueOnce({});
    const result = await callAsSession(deps, ctx, "/api/app/me/password", "patch", { body: { current_password: "a", new_password: "b" } });
    expect(result.ok).toBe(true);
    expect(cookies.write).toHaveBeenCalledTimes(1);
    const newId = String(cookies.write.mock.calls[0]?.[0]);
    expect(newId).not.toBe(sessionId);
    expect((await store.read(newId))?.mustChangePassword).toBe(false);
  });

  it("a failed password change keeps the flag", async () => {
    const { deps, ctx, call, cookies } = await setup({ mustChangePassword: true });
    call.mockRejectedValueOnce(Object.assign(new Error("x"), { status: 422 }));
    await callAsSession(deps, ctx, "/api/app/me/password", "patch", { body: { current_password: "a", new_password: "b" } }).catch(() => undefined);
    expect(cookies.write).not.toHaveBeenCalled();
  });

  it("an unflagged session calls any route as before", async () => {
    const { deps, ctx, call } = await setup();
    call.mockResolvedValueOnce({ items: [] });
    expect((await callAsSession(deps, ctx, "/api/app/employee/employees", "get", {})).ok).toBe(true);
    expect(call).toHaveBeenCalledTimes(1);
  });
});

describe("callRawAsSession: a flagged session", () => {
  it("refuses a download and sends no API request", async () => {
    const { store, cookies } = await setup();
    const callRaw = vi.fn();
    const session = baseSession({ mustChangePassword: true });
    const sessionId = await store.create(session);
    const result = await callRawAsSession({ api: { callRaw } as never, store, cookies }, { sessionId, session, clientIp: "203.0.113.7" }, "/api/app/employee/import/template", "get", {});
    expect(result).toEqual(REFUSED);
    expect(callRaw).not.toHaveBeenCalled();
  });
});

describe("signIn: the flag of the account", () => {
  const authDeps = (user: Record<string, unknown>) => {
    const redis = createFakeRedis(() => NOW);
    const store = createSessionStore(redis, { now: () => NOW });
    const call = vi.fn().mockResolvedValue({
      accessToken: "a",
      refreshToken: "r",
      accessTokenExpiresIn: 900,
      refreshTokenExpiresIn: 3600,
      user: { id: "acc-1", email: null, status: "ACTIVE", role: "staff", permissions: [], profile: { first_name: "A", last_name: null, photo: null }, ...user },
    });
    const deps: AuthSessionDeps = { store, api: { call } as never, cookies: { read: () => undefined, write: vi.fn(), clear: vi.fn() }, clientIp: "203.0.113.7", now: () => NOW };
    return { deps, store };
  };

  it("AC114 BFF: stores must_change_password true from the login reply", async () => {
    const { deps, store } = authDeps({ must_change_password: true });
    await signIn(deps, { identifier: "mdl202612220001", password: "pw" });
    const id = String((deps.cookies.write as ReturnType<typeof vi.fn>).mock.calls[0]?.[0]);
    expect((await store.read(id))?.mustChangePassword).toBe(true);
  });

  it("stores false when the reply has no flag", async () => {
    const { deps, store } = authDeps({});
    await signIn(deps, { identifier: "budi01", password: "pw" });
    const id = String((deps.cookies.write as ReturnType<typeof vi.fn>).mock.calls[0]?.[0]);
    expect((await store.read(id))?.mustChangePassword).toBe(false);
  });
});
