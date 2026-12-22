// @vitest-environment jsdom
// T27: the route shells of the announcement HR screens. Guards are UX only (FS01); the API RequirePerm decides.
import { isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import type { ResponsePermissionItemDTO } from "@/lib/contract-types";
import { SIDEBAR_GROUPS, filterSidebarGroups, type PermPredicate } from "@/components/layout/sidebar.config";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { classifyPermission } from "@/features/rbac/permission/permission-scopes";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import { Route as AnnouncementListRoute } from "@/app/(application)/announcement/index";
import { Route as AnnouncementNewRoute } from "@/app/(application)/announcement/new";
import { Route as AnnouncementDetailRoute } from "@/app/(application)/announcement/$id/index";
import { Route as AnnouncementEditRoute } from "@/app/(application)/announcement/$id/edit";

type Guarded = { options: { beforeLoad?: (context: never) => unknown } };

function makeUser(permissions: string[]): AuthUser {
  return {
    id: "u1",
    email: "hr@example.com",
    status: "ACTIVE",
    role: "staff",
    is_system: false,
    permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
  };
}

/** Runs the real `beforeLoad` of a route with a store that holds `permissions` (is_system false). */
function runGuard(route: Guarded, permissions: string[] | null): unknown {
  const store = createStore();
  if (permissions) store.set(currentUserAtom, makeUser(permissions));
  const beforeLoad = route.options.beforeLoad as unknown as (context: {
    context: { store: typeof store };
    params: Record<string, string>;
  }) => unknown;
  return beforeLoad({ context: { store }, params: { id: "a1" } });
}

function redirects(route: Guarded, permissions: string[] | null): boolean {
  try {
    runGuard(route, permissions);
    return false;
  } catch (error) {
    return isRedirect(error);
  }
}

const GUARDED: ReadonlyArray<readonly [string, Guarded, PermissionKey]> = [
  ["/announcement", AnnouncementListRoute, PERMISSIONS.announcement.read],
  ["/announcement/new", AnnouncementNewRoute, PERMISSIONS.announcement.manage],
  ["/announcement/$id", AnnouncementDetailRoute, PERMISSIONS.announcement.read],
  ["/announcement/$id/edit", AnnouncementEditRoute, PERMISSIONS.announcement.manage],
];

describe("announcement route guards (FQ04; UX only, the API RequirePerm decides)", () => {
  it.each(GUARDED)("%s redirects an account without its key and passes one with it", (_path, route, key) => {
    expect(redirects(route, [])).toBe(true);
    expect(redirects(route, ["employee:read"])).toBe(true);
    expect(redirects(route, [key])).toBe(false);
  });

  it.each(GUARDED)("%s skips the guard before /me has loaded (bootstrap race)", (_path, route) => {
    expect(redirects(route, null)).toBe(false);
  });

  it("announcement:read alone does not open the create or edit page", () => {
    expect(redirects(AnnouncementNewRoute, [PERMISSIONS.announcement.read])).toBe(true);
    expect(redirects(AnnouncementEditRoute, [PERMISSIONS.announcement.read])).toBe(true);
  });

  it("announcement:publish alone opens no page (the key depends on manage, and manage on read)", () => {
    for (const [, route] of GUARDED) expect(redirects(route, [PERMISSIONS.announcement.publish])).toBe(true);
  });
});

/** Runs the real `validateSearch` of a route. */
const search = (route: { options: object }, input: Record<string, unknown>): Record<string, unknown> => {
  const validate = (route.options as { validateSearch?: unknown }).validateSearch;
  if (typeof validate !== "function") throw new Error("route has no validateSearch");
  return validate(input) as Record<string, unknown>;
};

describe("validateSearch uses the shared URL schema and never throws (FD04, FS11)", () => {
  it("/announcement keeps valid filters from the URL", () => {
    const parsed = search(AnnouncementListRoute, {
      status: "PUBLISHED",
      company_id: "11111111-1111-4111-8111-111111111111",
      page: "2",
      take: "25",
      sortBy: "title",
      sortOrder: "asc",
    });
    expect(parsed).toMatchObject({
      status: "PUBLISHED",
      company_id: "11111111-1111-4111-8111-111111111111",
      page: 2,
      take: 25,
      sortBy: "title",
      sortOrder: "asc",
    });
  });

  it("/announcement falls back to the default for a bad value and drops an unknown key", () => {
    const parsed = search(AnnouncementListRoute, { status: "SUPERSEDED", take: "9999", q: "budi" });
    expect(parsed.status).toBeUndefined();
    expect(parsed.take).toBe(25);
    expect(parsed).not.toHaveProperty("q");
  });

  it("/announcement/$id keeps the version, the filter, and the page of the recipient table", () => {
    expect(search(AnnouncementDetailRoute, { version: "2", ack_status: "pending", ack_page: "3", ack_take: "25" })).toMatchObject({
      version: 2,
      ack_status: "pending",
      ack_page: 3,
      ack_take: 25,
    });
  });

  it("/announcement/$id drops a bad version or status and carries no personal data", () => {
    const parsed = search(AnnouncementDetailRoute, { version: "0", ack_status: "done", search: "Budi Santoso", employee_id: "e1" });
    expect(parsed.version).toBeUndefined();
    expect(parsed.ack_status).toBeUndefined();
    expect(parsed).not.toHaveProperty("search");
    expect(parsed).not.toHaveProperty("employee_id");
  });

  it("/announcement/$id/edit keeps only the version", () => {
    const parsed = search(AnnouncementEditRoute, { version: "2", ack_status: "pending" });
    expect(parsed).toMatchObject({ version: 2 });
    expect(parsed).not.toHaveProperty("ack_status");
  });
});

function labelsOf(items: { title?: string; items?: unknown[] }[]): string[] {
  return items.map((item) => item.title ?? "");
}

const canFrom = (keys: string[]): PermPredicate => (perm) => (Array.isArray(perm) ? perm : [perm]).some((key) => keys.includes(key));

describe("sidebar item Pengumuman in the group Karyawan (FS01, N4)", () => {
  it("shows with announcement:read, after the employee items", () => {
    const group = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.announcement.read])).find((g) => g.label === "Karyawan");
    expect(group?.items.map((item) => [item.title, item.url])).toEqual([["Pengumuman", "/announcement"]]);
  });

  it("shows the employee items and Pengumuman together for an account with both keys", () => {
    const group = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.employee.read, PERMISSIONS.announcement.read])).find(
      (g) => g.label === "Karyawan",
    );
    expect(labelsOf(group?.items ?? [])).toEqual(["Daftar Karyawan", "Kontrak Segera Habis", "Pengumuman"]);
  });

  it("is hidden without announcement:read", () => {
    const groups = filterSidebarGroups(SIDEBAR_GROUPS, canFrom([PERMISSIONS.employee.read, PERMISSIONS.announcement.manage]));
    expect(labelsOf(groups.flatMap((g) => g.items))).not.toContain("Pengumuman");
  });
});

describe("each announcement key has a permission scope (N4)", () => {
  const item = (key: string): ResponsePermissionItemDTO => ({ key, description: key, module: key.split(":")[0] ?? "unknown" });

  it.each([PERMISSIONS.announcement.read, PERMISSIONS.announcement.manage, PERMISSIONS.announcement.publish])(
    "%s is not unknown",
    (key) => {
      expect(classifyPermission(item(key))).toMatchObject({ id: "announcement", module: "announcement", label: "Pengumuman" });
    },
  );
});

// The glob has no `(application)` in it: the parentheses are glob syntax and match nothing. The path filter keeps the module.
const allSources = import.meta.glob<string>("/src/app/**/*.tsx", { query: "?raw", import: "default", eager: true });
const sources = Object.fromEntries(Object.entries(allSources).filter(([path]) => path.includes("/(application)/announcement/")));

describe("the route files stay thin (FA01, FD07)", () => {
  it("finds the four route files", () => {
    expect(Object.keys(sources)).toHaveLength(4);
  });

  it("no route file calls a service or a server function, or reads process.env", () => {
    for (const source of Object.values(sources)) expect(source).not.toMatch(/\.service"|\.functions"|process\.env/);
  });
});
