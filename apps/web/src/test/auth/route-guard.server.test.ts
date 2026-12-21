// @vitest-environment jsdom
import { QueryClient } from "@tanstack/react-query";
import { createStore } from "jotai";
import { describe, expect, it, vi } from "vitest";

// T21 finding 3 (BR4, AC19): the shell renders on the server and the request store holds the user, so the
// route guards must run there too. A user without the key gets the redirect before the page HTML.
vi.mock("@/lib/ssr", () => ({ isServer: true }));
vi.mock("@/features/me/act-as/act-as.service", () => ({
  status: vi.fn(),
  listTargets: vi.fn(),
  startSession: vi.fn(),
  resumeSession: vi.fn(),
  endSession: vi.fn(),
}));

import * as actAsService from "@/features/me/act-as/act-as.service";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { requirePermission } from "@/features/auth/require-permission";
import { requireUserManagementAccess } from "@/features/user/user-access";
import { PERMISSIONS } from "@/shared/permissions";

const userWith = (permissions: string[]): AuthUser => ({
  id: "u1",
  email: "a@b.com",
  status: "ACTIVE",
  role: "staff",
  permissions,
  profile: { first_name: "Mika", last_name: null, photo: null },
});

describe("route guards on the server", () => {
  it("requirePermission redirects a user without the key", () => {
    const store = createStore();
    store.set(currentUserAtom, userWith([]));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).toThrow();
  });

  it("requirePermission passes a user with the key and a request without a user", () => {
    const store = createStore();
    expect(() => requirePermission(store, PERMISSIONS.user.read)).not.toThrow();
    store.set(currentUserAtom, userWith([PERMISSIONS.user.read]));
    expect(() => requirePermission(store, PERMISSIONS.user.read)).not.toThrow();
  });

  it("requireUserManagementAccess redirects a user without user:read and without the act-as capability", async () => {
    vi.mocked(actAsService.status).mockResolvedValue({ can_start: false, session: null });
    const store = createStore();
    store.set(currentUserAtom, userWith([]));
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    await expect(requireUserManagementAccess({ store, queryClient })).rejects.toBeDefined();
  });
});
