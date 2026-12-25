// @vitest-environment jsdom
// T22: the route shells of attendance (employee shell and backoffice). Guards are UX only (FS01); the API RequirePerm decides.
import { isRedirect } from "@tanstack/react-router";
import { createStore } from "jotai";
import { describe, expect, it } from "vitest";
import type { ResponsePermissionItemDTO } from "@/lib/contract-types";
import { SIDEBAR_GROUPS, filterSidebarGroups, type PermPredicate } from "@/components/layout/sidebar.config";
import { EMPLOYEE_NAV_ITEMS } from "@/components/employee-shell/bottom-nav";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { classifyPermission } from "@/features/rbac/permission/permission-scopes";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import { Route as RecordsRoute } from "@/app/(application)/attendance/records/index";
import { Route as RecordDetailRoute } from "@/app/(application)/attendance/records/$id";
import { Route as AnomaliesRoute } from "@/app/(application)/attendance/anomalies/index";
import { Route as GeofencesRoute } from "@/app/(application)/attendance/geofences/index";
import { Route as GeofenceDetailRoute } from "@/app/(application)/attendance/geofences/$locationId/index";
import { Route as GeofenceVersionNewRoute } from "@/app/(application)/attendance/geofences/$locationId/versions/new";
import { Route as ExceptionsRoute } from "@/app/(application)/attendance/geofence-exceptions/index";
import { Route as ExportRoute } from "@/app/(application)/attendance/export/index";
import { Route as CorrectionsReportRoute } from "@/app/(application)/attendance/reports/corrections";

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
  return beforeLoad({ context: { store }, params: { id: "r1", locationId: "l1" } });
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
  ["/attendance/records", RecordsRoute, PERMISSIONS.attendance.read],
  ["/attendance/records/$id", RecordDetailRoute, PERMISSIONS.attendance.read],
  ["/attendance/anomalies", AnomaliesRoute, PERMISSIONS.attendance.read],
  ["/attendance/geofences", GeofencesRoute, PERMISSIONS.attendance.geofenceManage],
  ["/attendance/geofences/$locationId", GeofenceDetailRoute, PERMISSIONS.attendance.geofenceManage],
  ["/attendance/geofences/$locationId/versions/new", GeofenceVersionNewRoute, PERMISSIONS.attendance.geofenceManage],
  ["/attendance/geofence-exceptions", ExceptionsRoute, PERMISSIONS.attendance.geofenceManage],
  ["/attendance/export", ExportRoute, PERMISSIONS.attendance.export],
  ["/attendance/reports/corrections", CorrectionsReportRoute, PERMISSIONS.attendance.auditRead],
];

describe("attendance HR route guards (FQ04; UX only, the API RequirePerm decides)", () => {
  it.each(GUARDED)("%s redirects an account without its key and passes one with it", (_path, route, key) => {
    expect(redirects(route, [])).toBe(true);
    expect(redirects(route, ["employee:read"])).toBe(true);
    expect(redirects(route, [key])).toBe(false);
  });

  it.each(GUARDED)("%s skips the guard before /me has loaded (bootstrap race)", (_path, route) => {
    expect(redirects(route, null)).toBe(false);
  });

  it("another attendance key does not open a page (each page has its own key)", () => {
    expect(redirects(ExportRoute, [PERMISSIONS.attendance.read])).toBe(true);
    expect(redirects(CorrectionsReportRoute, [PERMISSIONS.attendance.read, PERMISSIONS.attendance.export])).toBe(true);
    expect(redirects(GeofencesRoute, [PERMISSIONS.attendance.read, PERMISSIONS.attendance.correct])).toBe(true);
    expect(redirects(RecordsRoute, [PERMISSIONS.attendance.geofenceManage])).toBe(true);
  });

  it("attendance:evidence:read and attendance:correct alone open no page (they depend on attendance:read)", () => {
    for (const [, route] of GUARDED) {
      expect(redirects(route, [PERMISSIONS.attendance.evidenceRead])).toBe(true);
      expect(redirects(route, [PERMISSIONS.attendance.correct])).toBe(true);
    }
  });
});

const canFrom = (keys: string[]): PermPredicate => (perm) => (Array.isArray(perm) ? perm : [perm]).some((key) => keys.includes(key));

const absensiGroup = (keys: string[]) => filterSidebarGroups(SIDEBAR_GROUPS, canFrom(keys)).find((group) => group.label === "Absensi");

describe("sidebar group Absensi (FS01)", () => {
  it("is hidden for an account without an attendance key", () => {
    expect(absensiGroup([PERMISSIONS.employee.read, PERMISSIONS.schedule.read])).toBeUndefined();
  });

  it("shows each item only with its own key", () => {
    const titles = (keys: string[]) => absensiGroup(keys)?.items.map((item) => [item.title, item.url]);
    expect(titles([PERMISSIONS.attendance.read])).toEqual([
      ["Riwayat Absensi", "/attendance/records"],
      ["Antrean Anomali", "/attendance/anomalies"],
    ]);
    expect(titles([PERMISSIONS.attendance.geofenceManage])).toEqual([
      ["Titik Absen", "/attendance/geofences"],
      ["Pengecualian Titik Absen", "/attendance/geofence-exceptions"],
    ]);
    expect(titles([PERMISSIONS.attendance.export])).toEqual([["Tarik Data", "/attendance/export"]]);
    expect(titles([PERMISSIONS.attendance.auditRead])).toEqual([["Laporan Koreksi", "/attendance/reports/corrections"]]);
  });

  it("sits after Jadwal Kerja and before Cuti dan Lembur", () => {
    const labels = filterSidebarGroups(SIDEBAR_GROUPS, () => true).map((group) => group.label);
    expect(labels.indexOf("Absensi")).toBe(labels.indexOf("Jadwal Kerja") + 1);
    expect(labels.indexOf("Cuti dan Lembur")).toBe(labels.indexOf("Absensi") + 1);
  });

  it("names no item with a word the UI rules forbid (AC24, DS-W)", () => {
    const titles = SIDEBAR_GROUPS.find((group) => group.label === "Absensi")?.items.map((item) => item.title ?? "") ?? [];
    expect(titles.length).toBeGreaterThan(0);
    for (const title of titles) expect(title).not.toMatch(/potongan|denda|sanksi|geofence|zona/i);
  });
});

describe("bottom navigation item Absensi (ui.md → Entry points)", () => {
  it("lists Absensi (/me/attendance) right after Jadwal", () => {
    expect(EMPLOYEE_NAV_ITEMS.map((item) => [item.label, String(item.to)])).toEqual([
      ["Beranda", "/me/home"],
      ["Jadwal", "/me/schedule"],
      ["Absensi", "/me/attendance"],
      ["Permohonan", "/me/permohonan"],
      ["Pengumuman", "/me/announcements"],
      ["Akun", "/me"],
    ]);
  });
});

describe("each attendance key has a permission scope (FS01)", () => {
  const item = (key: string): ResponsePermissionItemDTO => ({ key, description: key, module: key.split(":")[0] ?? "unknown" });

  it.each(Object.values(PERMISSIONS.attendance))("%s is not unknown", (key) => {
    expect(classifyPermission(item(key))).toMatchObject({ id: "attendance", module: "attendance", label: "Absensi" });
  });
});

// The glob has no `(application)` in it: the parentheses are glob syntax and match nothing. The path filter keeps the module.
const allSources = import.meta.glob<string>("/src/app/**/*.tsx", { query: "?raw", import: "default", eager: true });
const hrSources = Object.fromEntries(Object.entries(allSources).filter(([path]) => path.includes("/(application)/attendance/")));
const employeeSources = Object.fromEntries(Object.entries(allSources).filter(([path]) => path.includes("/(employee)/me/attendance/")));

describe("the route files stay thin (FA01, FD07)", () => {
  it("finds the nine HR route files and the two employee route files", () => {
    expect(Object.keys(hrSources)).toHaveLength(9);
    expect(Object.keys(employeeSources).sort()).toEqual([
      "/src/app/(employee)/me/attendance/history.tsx",
      "/src/app/(employee)/me/attendance/index.tsx",
    ]);
  });

  it("no route file calls a service or a server function, or reads process.env", () => {
    for (const source of [...Object.values(hrSources), ...Object.values(employeeSources)]) {
      expect(source).not.toMatch(/\.service"|\.functions"|process\.env/);
    }
  });

  it("every HR route file guards with requirePermission (no unguarded HR page)", () => {
    for (const source of Object.values(hrSources)) expect(source).toMatch(/requirePermission\(context\.store, PERMISSIONS\.attendance\./);
  });

  it("the employee routes take no permission key: own rows, the API reads the employee from the token (S01 exception)", () => {
    for (const source of Object.values(employeeSources)) {
      expect(source).not.toMatch(/requirePermission|PERMISSIONS\./);
    }
  });
});
