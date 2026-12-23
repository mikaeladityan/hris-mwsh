// @vitest-environment jsdom
// T24: the route guards of the import pages follow the permission matrices of settings/ui.md, organization/ui.md,
// and rbac/ui.md (FS01, FQ04, AC88). The guard is UX only; the API `RequirePerm` stays the authority.
import { isNotFound, isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requireContractTypeImportAccess } from "@/features/organization/contract-type-import/import-access";
import { requireSettingsImportAccess } from "@/features/settings/master-data/import/import-access";
import { IMPORT_LISTS } from "@/features/settings/master-data/import/import.rules";
import { parseImportSearch } from "@/lib/import-search";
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

const MANAGE = PERMISSIONS.masterData.manage;
const ALL = PERMISSIONS.company.accessAll;

const redirected = (run: () => unknown) => {
  try {
    run();
  } catch (error) {
    return isRedirect(error);
  }
  return false;
};
const notFoundThrown = (run: () => unknown) => {
  try {
    run();
  } catch (error) {
    return isNotFound(error);
  }
  return false;
};

describe("requireSettingsImportAccess (`/master-data/import/$list`)", () => {
  const NON_COMPANY = IMPORT_LISTS.filter((list) => list !== "companies");

  it.each(NON_COMPANY)("%s: master-data:manage opens the page", (list) => {
    expect(requireSettingsImportAccess(storeWith([MANAGE]), list)).toBe(list);
  });

  it.each(NON_COMPANY)("%s: an account without master-data:manage is redirected", (list) => {
    expect(redirected(() => requireSettingsImportAccess(storeWith([ALL]), list))).toBe(true);
  });

  it("companies: master-data:manage and company:access:all open the page", () => {
    expect(requireSettingsImportAccess(storeWith([MANAGE, ALL]), "companies")).toBe("companies");
  });

  it("companies: master-data:manage without company:access:all is refused on a direct visit (AC88)", () => {
    expect(redirected(() => requireSettingsImportAccess(storeWith([MANAGE]), "companies"))).toBe(true);
  });

  it("companies: company:access:all without master-data:manage is refused", () => {
    expect(redirected(() => requireSettingsImportAccess(storeWith([ALL]), "companies"))).toBe(true);
  });

  it.each(["day-types", "privacy-change-categories", "contract-types", "foo"])("an unknown list '%s' is not found", (list) => {
    expect(notFoundThrown(() => requireSettingsImportAccess(storeWith([MANAGE, ALL]), list))).toBe(true);
  });

  it("does nothing before the user is loaded (bootstrap race), but an unknown list is still not found", () => {
    expect(requireSettingsImportAccess(storeWith(null), "companies")).toBe("companies");
    expect(notFoundThrown(() => requireSettingsImportAccess(storeWith(null), "foo"))).toBe(true);
  });
});

describe("requireContractTypeImportAccess (`/master-data/import/contract-types`)", () => {
  it("master-data:manage opens the page and needs no company key (contract types are global)", () => {
    expect(() => requireContractTypeImportAccess(storeWith([MANAGE]))).not.toThrow();
  });

  it("an account without master-data:manage is redirected (AC48)", () => {
    expect(redirected(() => requireContractTypeImportAccess(storeWith([ALL])))).toBe(true);
    expect(redirected(() => requireContractTypeImportAccess(storeWith([])))).toBe(true);
  });
});

describe("parseImportSearch (`import` keeps the import_id)", () => {
  const ID = "11111111-1111-4111-8111-111111111111";

  it("keeps a valid import id", () => {
    expect(parseImportSearch({ import: ID })).toEqual({ import: ID });
  });

  it.each([{}, { import: "" }, { import: "not-a-guid" }, { import: 5 }, { import: [ID] }, { import: `${ID}/../x` }])(
    "drops %j",
    (search) => {
      expect(parseImportSearch(search)).toEqual({ import: undefined });
    },
  );
});
