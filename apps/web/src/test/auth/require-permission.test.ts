// @vitest-environment jsdom
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import { requirePermission } from "@/features/auth/require-permission";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";
import type { AuthUser } from "@/features/auth/auth.schema";

function makeUser(overrides: Partial<AuthUser> = {}): AuthUser {
  return {
    id: "u1",
    email: "a@b.com",
    status: "ACTIVE",
    role: "STAFF",
    permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
    ...overrides,
  };
}

describe("requirePermission", () => {
  it("does nothing when no user is loaded yet (bootstrap race)", () => {
    const store = createStore();
    expect(() => requirePermission(store, PERMISSIONS.user.read)).not.toThrow();
  });

  it("passes when the user holds the required permission", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: [PERMISSIONS.user.read] }));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).not.toThrow();
  });

  it("passes when the user holds at least one of an array of required permissions", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: [PERMISSIONS.activityLog.read] }));
    expect(() =>
      requirePermission(store, [PERMISSIONS.user.read, PERMISSIONS.activityLog.read]),
    ).not.toThrow();
  });

  it("redirects when the user lacks the required permission", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: [] }));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).toThrow();
  });

  it("bypasses the check for a wildcard-permission super-admin", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ permissions: ["*"] }));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).not.toThrow();
  });

  it("bypasses the check for the developer super-admin role", () => {
    const store = createStore();
    store.set(currentUserAtom, makeUser({ role: "developer", permissions: [] }));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).not.toThrow();
  });
});
