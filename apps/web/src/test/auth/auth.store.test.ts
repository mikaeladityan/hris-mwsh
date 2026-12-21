import { createStore } from "jotai";
import { beforeEach, describe, expect, it } from "vitest";
import {
  actAsSessionAtom,
  beginActAsAtom,
  clearSessionAtom,
  currentUserAtom,
  endActAsAtom,
  isActAsAtom,
  isAuthenticatedAtom,
  isSuperAdminAtom,
  setSessionAtom,
} from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

const user: AuthUser = {
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "STAFF",
  permissions: [],
  profile: { first_name: "Mika", last_name: null, photo: null },
};

const target: AuthUser = { ...user, id: "t1", email: "t@b.com" };
const actAsSession = {
  target: { id: "t1", email: "t@b.com", name: "Target" },
  started_at: new Date("2026-12-21T09:00:00.000Z"),
  expires_at: new Date("2026-12-21T10:00:00.000Z"),
};

// Fresh isolated store per test — atoms are module-defined but state lives in the store.
let store: ReturnType<typeof createStore>;
beforeEach(() => {
  store = createStore();
});

describe("auth.store", () => {
  it("starts unauthenticated with no user", () => {
    expect(store.get(currentUserAtom)).toBeNull();
    expect(store.get(isAuthenticatedAtom)).toBe(false);
  });

  it("setSessionAtom sets the user and flips isAuthenticated", () => {
    store.set(setSessionAtom, { user });

    expect(store.get(currentUserAtom)).toEqual(user);
    expect(store.get(isAuthenticatedAtom)).toBe(true);
  });

  it("isSuperAdminAtom is true for an is_system account regardless of role/perms", () => {
    // BE system positions bypass requirePerm; FE must mirror that from the
    // is_system flag instead of relying only on the hardcoded role list.
    store.set(setSessionAtom, { user: { ...user, is_system: true } });
    expect(store.get(isSuperAdminAtom)).toBe(true);
  });

  it("isSuperAdminAtom stays false for a plain staff account", () => {
    store.set(setSessionAtom, { user });
    expect(store.get(isSuperAdminAtom)).toBe(false);
  });

  it("clearSessionAtom wipes the user and the act-as state", () => {
    store.set(setSessionAtom, { user });
    store.set(beginActAsAtom, { user: target, session: actAsSession });
    store.set(clearSessionAtom);

    expect(store.get(currentUserAtom)).toBeNull();
    expect(store.get(actAsSessionAtom)).toBeNull();
    expect(store.get(isAuthenticatedAtom)).toBe(false);
  });

  // Replaces the token atom tests: the tab keeps the session facts only, never a token (AC3, BR2).
  it("begin and end of act-as move only the session facts and the user", () => {
    store.set(setSessionAtom, { user });
    store.set(beginActAsAtom, { user: target, session: actAsSession });

    expect(store.get(isActAsAtom)).toBe(true);
    expect(store.get(currentUserAtom)?.id).toBe("t1");

    store.set(endActAsAtom);

    expect(store.get(isActAsAtom)).toBe(false);
    expect(store.get(currentUserAtom)?.id).toBe("u1");
  });
});
