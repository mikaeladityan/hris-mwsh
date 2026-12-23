// @vitest-environment jsdom
// T11 (session persistence): a 401 with a reason loads the login page with the fixed notice (SP-BR17, SP-AC19 BFF side). 503 never ends the session.
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { registerAuthHandlers } from "@/features/auth/auth.handlers";
import { currentUserAtom, setSessionAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ApiClientError } from "@/lib/api-error";
import { unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import { jotaiStore } from "@/lib/store";

const USER: AuthUser = {
  id: "own",
  email: "own@example.test",
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: "O", last_name: null, photo: null },
};

const fail = (status: number, message: string, body?: Json): BffResult<Json> => ({ ok: false, status, message, body });

beforeEach(() => {
  registerAuthHandlers();
  jotaiStore.set(setSessionAtom, { user: USER });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("401 with a reason code", () => {
  it.each([
    ["SESSION_IDLE_EXPIRED", "/login?notice=idle"],
    ["SESSION_ABSOLUTE_EXPIRED", "/login?notice=expired"],
    ["SESSION_REMOTE_ENDED", "/login?notice=ended"],
    ["SESSION_PASSWORD_CHANGED", "/login?notice=password_changed"],
    ["SESSION_REUSE", "/login?notice=security"],
  ])("%s clears the session of the tab and loads %s", (code, path) => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    expect(() => unwrapBff(fail(401, "Sesi berakhir", { code }))).toThrow(ApiClientError);
    expect(jotaiStore.get(currentUserAtom)).toBeNull();
    expect(assign).toHaveBeenCalledWith(path);
  });

  it("a 401 with no known reason clears the session and does not load a login page by hand", () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    expect(() => unwrapBff(fail(401, "Sesi berakhir", { code: "UNAUTHORIZED" }))).toThrow(ApiClientError);
    expect(jotaiStore.get(currentUserAtom)).toBeNull();
    expect(assign).not.toHaveBeenCalled();
  });

  it("never puts the server message in the URL", () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    expect(() => unwrapBff(fail(401, "<script>alert(1)</script>", { code: "SESSION_IDLE_EXPIRED" }))).toThrow(ApiClientError);
    expect(String(assign.mock.calls[0]?.[0])).toBe("/login?notice=idle");
  });
});

describe("503 keeps the session (SP-BR16, SP-BR23)", () => {
  it.each(["SESSION_BUSY", "SESSION_UNAVAILABLE"])("%s does not clear the session and does not redirect", (code) => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    expect(() => unwrapBff(fail(503, "Layanan sedang tidak tersedia", { code }))).toThrow(ApiClientError);
    expect(jotaiStore.get(currentUserAtom)?.id).toBe("own");
    expect(assign).not.toHaveBeenCalled();
  });
});
