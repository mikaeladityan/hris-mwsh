// @vitest-environment jsdom
// Replaces the tests of the removed browser-side token bridge. The tab reacts to a server answer that ends or limits the session (ADR 0033 §7).
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { registerAuthHandlers } from "@/features/auth/auth.handlers";
import { actAsSessionAtom, beginActAsAtom, currentUserAtom, setSessionAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ACT_AS_BLOCKED_MESSAGE, ApiClientError } from "@/lib/api-error";
import { ACT_AS_ENDED_CODE, unwrapBff, type BffResult, type Json } from "@/lib/bff-result";
import { jotaiStore } from "@/lib/store";
import { errorAtom } from "@/shared/store";

const USER: AuthUser = {
  id: "own",
  email: "own@example.test",
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: "O", last_name: null, photo: null },
};
const SESSION = {
  target: { id: "t1", email: "t@example.test", name: "T" },
  started_at: new Date("2026-12-21T09:00:00.000Z"),
  expires_at: new Date("2026-12-21T10:00:00.000Z"),
};

const fail = (status: number, message: string, body?: Json): BffResult<Json> => ({ ok: false, status, message, body });

beforeEach(() => {
  registerAuthHandlers();
  jotaiStore.set(setSessionAtom, { user: USER });
});
afterEach(() => {
  vi.unstubAllGlobals();
});

describe("auth handlers", () => {
  it("a 401 clears the session of the tab", () => {
    expect(() => unwrapBff(fail(401, "Sesi berakhir"))).toThrow(ApiClientError);
    expect(jotaiStore.get(currentUserAtom)).toBeNull();
  });

  it("a 403 for an inactive account clears the session and loads the inactive notice", () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });

    expect(() => unwrapBff(fail(403, "Account is not active"))).toThrow(ApiClientError);

    expect(jotaiStore.get(currentUserAtom)).toBeNull();
    expect(assign).toHaveBeenCalledWith("/login?notice=inactive");
  });

  it("an ACT_AS_BLOCKED answer shows the fixed message and keeps the session", () => {
    expect(() => unwrapBff(fail(403, "raw", { code: "ACT_AS_BLOCKED" }))).toThrow(ACT_AS_BLOCKED_MESSAGE);

    expect(jotaiStore.get(errorAtom)).toMatchObject({ message: ACT_AS_BLOCKED_MESSAGE });
    expect(jotaiStore.get(currentUserAtom)?.id).toBe("own");
  });

  it("an ACT_AS_ENDED answer ends the act-as state and restores the own user, not the whole session", () => {
    jotaiStore.set(beginActAsAtom, { user: { ...USER, id: "t1" }, session: SESSION });

    expect(() => unwrapBff(fail(401, "ended", { code: ACT_AS_ENDED_CODE }))).toThrow(ApiClientError);

    expect(jotaiStore.get(actAsSessionAtom)).toBeNull();
    expect(jotaiStore.get(currentUserAtom)?.id).toBe("own");
  });
});
