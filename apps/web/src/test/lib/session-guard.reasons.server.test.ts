// T11 (session persistence): the answer of the guard carries a stable code and the notice (SP-BR16, SP-BR17, SP-BR23; SP-AC23, SP-AB17).
import { describe, expect, it, vi } from "vitest";
import { guardSession } from "@/lib/session-guard.server";
import { SessionError } from "@/lib/session.server";

const run = async (error: SessionError) => {
  const deps = { resolve: vi.fn(async (): Promise<string> => { throw error; }), clearCookie: vi.fn(), setNoStore: vi.fn() };
  const thrown = await guardSession(deps).catch((e: unknown) => e);
  expect(thrown).toBeInstanceOf(Response);
  const response = thrown as Response;
  return { deps, response, body: (await response.json()) as Record<string, unknown> };
};

describe("guardSession: reason codes", () => {
  it("answers 401 with the API code and the notice, and clears the cookie", async () => {
    const { deps, response, body } = await run(new SessionError(401, "Sesi berakhir", "SESSION_IDLE_EXPIRED"));
    expect(response.status).toBe(401);
    expect(body).toMatchObject({ code: "SESSION_IDLE_EXPIRED", notice: "idle" });
    expect(deps.clearCookie).toHaveBeenCalledTimes(1);
  });

  // Plan decision D-R1 (retro s2-F1, s4-F1, s6-F1): an ID that is gone, replaced, ended by a password change, or ended for an
  // unknown reason may belong to a browser that already holds a new cookie. The 401 keeps the cookie.
  it.each(["SESSION_REPLACED", "SESSION_PASSWORD_CHANGED", "SESSION_ENDED"])("answers 401 %s and keeps the cookie", async (code) => {
    const { deps, response, body } = await run(new SessionError(401, "Sesi berakhir", code));
    expect(response.status).toBe(401);
    expect(body).toMatchObject({ code });
    expect(deps.clearCookie).not.toHaveBeenCalled();
  });

  it.each(["SESSION_IDLE_EXPIRED", "SESSION_ABSOLUTE_EXPIRED", "SESSION_REMOTE_ENDED", "SESSION_REUSE"])(
    "still clears the cookie for %s, a reason that proves the session dead",
    async (code) => {
      const { deps } = await run(new SessionError(401, "Sesi berakhir", code));
      expect(deps.clearCookie).toHaveBeenCalledTimes(1);
    },
  );

  it("answers 401 UNAUTHORIZED with no notice when there is no reason", async () => {
    const { body } = await run(new SessionError(401));
    expect(body).toMatchObject({ code: "UNAUTHORIZED" });
    expect(body).not.toHaveProperty("notice");
  });

  it("answers 503 SESSION_UNAVAILABLE and keeps the cookie when Redis is unreachable (SP-AC23)", async () => {
    const { deps, response, body } = await run(new SessionError(503, "Layanan sesi tidak tersedia", "SESSION_UNAVAILABLE"));
    expect(response.status).toBe(503);
    expect(body).toMatchObject({ code: "SESSION_UNAVAILABLE" });
    expect(deps.clearCookie).not.toHaveBeenCalled();
  });

  it("answers 503 SESSION_BUSY and keeps the cookie for a busy lock or a failed refresh", async () => {
    const { deps, body } = await run(new SessionError(503, "busy", "SESSION_BUSY"));
    expect(body).toMatchObject({ code: "SESSION_BUSY" });
    expect(deps.clearCookie).not.toHaveBeenCalled();
  });
});
