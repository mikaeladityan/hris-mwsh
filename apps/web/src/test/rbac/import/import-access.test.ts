// @vitest-environment jsdom
// T24: the route guard of `/settings/import/$target` (rbac/ui.md → Import, BR12, AC17). Each manage key opens only its
// own target, and both targets also need `company:access:all`, on a direct visit too. UX only; the API is the authority.
import { isNotFound, isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requireRbacImportAccess } from "@/features/rbac/import/import-access";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

function storeWith(permissions: PermissionKey[] | null) {
  const store = createStore();
  if (permissions) {
    const user: AuthUser = {
      id: "u1",
      email: "a@b.com",
      status: "ACTIVE",
      role: "STAFF",
      permissions,
      profile: { first_name: "Mika", last_name: null, photo: null },
    };
    store.set(currentUserAtom, user);
  }
  return store;
}

const DIVISION = PERMISSIONS.system.divisionManage;
const POSITION = PERMISSIONS.system.positionManage;
const ALL = PERMISSIONS.company.accessAll;

const thrown = (run: () => unknown) => {
  try {
    run();
  } catch (error) {
    return { redirect: isRedirect(error), notFound: isNotFound(error) };
  }
  return null;
};

describe("requireRbacImportAccess", () => {
  it("divisions: system:division:manage and company:access:all open the page", () => {
    expect(requireRbacImportAccess(storeWith([DIVISION, ALL]), "divisions")).toBe("divisions");
  });

  it("positions: system:position:manage and company:access:all open the page", () => {
    expect(requireRbacImportAccess(storeWith([POSITION, ALL]), "positions")).toBe("positions");
  });

  it("each manage key opens only its own target", () => {
    expect(thrown(() => requireRbacImportAccess(storeWith([DIVISION, ALL]), "positions"))).toEqual({ redirect: true, notFound: false });
    expect(thrown(() => requireRbacImportAccess(storeWith([POSITION, ALL]), "divisions"))).toEqual({ redirect: true, notFound: false });
  });

  it.each(["divisions", "positions"] as const)("%s: a manage key without company:access:all is refused on a direct visit", (target) => {
    const key = target === "divisions" ? DIVISION : POSITION;
    expect(thrown(() => requireRbacImportAccess(storeWith([key]), target))).toEqual({ redirect: true, notFound: false });
  });

  it.each(["divisions", "positions"] as const)("%s: company:access:all alone is refused", (target) => {
    expect(thrown(() => requireRbacImportAccess(storeWith([ALL]), target))).toEqual({ redirect: true, notFound: false });
  });

  it.each(["roles", "accounts", "Divisions", ""])("an unknown target '%s' is not found", (target) => {
    expect(thrown(() => requireRbacImportAccess(storeWith([DIVISION, POSITION, ALL]), target))).toEqual({ redirect: false, notFound: true });
  });

  it("does nothing before the user is loaded (bootstrap race), but an unknown target is still not found", () => {
    expect(requireRbacImportAccess(storeWith(null), "divisions")).toBe("divisions");
    expect(thrown(() => requireRbacImportAccess(storeWith(null), "foo"))?.notFound).toBe(true);
  });
});
