import {
  CalendarCheck,
  CalendarClock,
  CalendarDays,
  CalendarRange,
  CalendarSync,
  Clock,
  ClipboardCheck,
  ClipboardList,
  Contact,
  Database,
  Download,
  FileClock,
  FileText,
  Home,
  History,
  ListChecks,
  MapPin,
  MapPinOff,
  Megaphone,
  Repeat,
  ScrollText,
  Users,
  ShieldCheck,
  SlidersHorizontal,
  TriangleAlert,
  Wallet,
  type LucideIcon,
} from "lucide-react";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import { RBAC_READ_PERMISSIONS } from "@/features/rbac/rbac-access";
import { MASTER_DATA_GROUPS } from "@/features/settings/master-data/master-data.groups";

/** Opens /settings (Struktur Organisasi). Same keys as BE READ_ANY (spec §8). */
export const SYSTEM_ADMIN_PERMS: PermissionKey[] = [...RBAC_READ_PERMISSIONS];

export type SidebarItemConfig = {
  title?: string;
  /** Search aliases inherited by descendant destinations. */
  keywords?: readonly string[];
  /** Section divider label rendered as an uppercase heading, not a link. */
  label?: string;
  url?: string;
  icon?: LucideIcon;
  badge?: number;
  /** Search of the link while `badge` is set (BR17). Without a badge the link has no search. */
  badgeSearch?: Record<string, string>;
  /** Extra path prefixes that also mark this item active (e.g. sibling tabs). */
  match?: string[];
  /** Path prefixes that belong to a sibling item: the leaf is not active on them, even when `url` is their prefix. */
  exclude?: string[];
  /**
   * Required when `url` redirects to another path (L060): the item is also active on
   * `path` when `search` accepts the URL search. `sidebar.redirect-active.test.ts` checks it.
   */
  activeOn?: { path: string; search: (search: unknown) => boolean };
  /**
   * Permission gate. The item is hidden unless the user holds this permission
   * (single key) or at least one of them (array). Omit to always show. Applied
   * by `filterSidebarItems`.
   */
  perm?: PermissionKey | PermissionKey[];
  /** Every listed permission is required in addition to the existing any-of `perm` gate. */
  allOf?: readonly PermissionKey[];
  /** The item also shows when the caller can start act-as (`can_start`), without `perm` (BR13, UX only). */
  orActAsStart?: boolean;
  items?: SidebarItemConfig[];
};

export type SidebarGroupConfig = {
  label?: string;
  keywords?: readonly string[];
  items: SidebarItemConfig[];
};

/** Static navigation tree. Add a new HRIS module as a new group or item here. */
export const SIDEBAR_GROUPS: SidebarGroupConfig[] = [
  {
    items: [{ title: "Dashboard", url: "/", icon: Home }],
  },
  // Own-account pages (Profil Saya, Daftar Alamat) live in the profile menu
  // (`account-menu-items.tsx`), not in a sidebar group (DS-L06).
  {
    label: "Karyawan",
    items: [
      { title: "Daftar Karyawan", url: "/employee", icon: Contact, perm: PERMISSIONS.employee.read },
      { title: "Kontrak Segera Habis", url: "/organization/contracts/expiring", icon: FileClock, perm: PERMISSIONS.employee.read },
      { title: "Pengumuman", url: "/announcement", icon: Megaphone, perm: PERMISSIONS.announcement.read },
    ],
  },
  // Three items, one guard each (calendar/ui.md → Decisions → Menu). All read the same key as their route.
  {
    label: "Kalender",
    items: [
      {
        title: "Kalender",
        url: "/calendar",
        icon: CalendarDays,
        perm: PERMISSIONS.calendar.read,
        // `/calendar` is a path prefix of the two sibling items below.
        exclude: ["/calendar/changes", "/calendar/source"],
      },
      { title: "Perubahan Kalender", url: "/calendar/changes", icon: CalendarClock, perm: PERMISSIONS.calendar.read },
      { title: "Sumber Hari Libur", url: "/calendar/source", icon: CalendarSync, perm: PERMISSIONS.calendar.read },
    ],
  },
  {
    label: "Privasi",
    items: [{ title: "Pemberitahuan Privasi", url: "/privacy-notice", icon: ScrollText, perm: PERMISSIONS.privacyNotice.read }],
  },
  {
    label: "Jadwal Kerja",
    keywords: ["jadwal", "shift", "jadwal mingguan", "pola kerja"],
    items: [
      { title: "Pola Kerja", url: "/schedule/patterns", icon: CalendarClock, perm: PERMISSIONS.schedule.read },
      { title: "Penetapan Pola", url: "/schedule/assignments", icon: CalendarRange, perm: PERMISSIONS.schedule.read },
      // The entry route sends a manager to the grid of the own location and everyone else to the list (BR55); the item stays active on every roster page.
      { title: "Jadwal Mingguan", url: "/schedule/rosters/entry", match: ["/schedule/rosters"], icon: CalendarDays, perm: PERMISSIONS.schedule.read },
      { title: "Siklus", url: "/schedule/cycles", icon: Repeat, perm: PERMISSIONS.schedule.read },
    ],
  },
  // Own punches are not here: the employee reaches them from the bottom navigation of the employee shell.
  {
    label: "Absensi",
    keywords: ["absen", "absensi", "kehadiran", "titik absen"],
    items: [
      { title: "Riwayat Absensi", url: "/attendance/records", icon: ClipboardList, perm: PERMISSIONS.attendance.read },
      { title: "Antrean Anomali", url: "/attendance/anomalies", icon: TriangleAlert, perm: PERMISSIONS.attendance.read },
      { title: "Titik Absen", url: "/attendance/geofences", icon: MapPin, perm: PERMISSIONS.attendance.geofenceManage },
      { title: "Pengecualian Titik Absen", url: "/attendance/geofence-exceptions", icon: MapPinOff, perm: PERMISSIONS.attendance.geofenceManage },
      { title: "Tarik Data", url: "/attendance/export", icon: Download, perm: PERMISSIONS.attendance.export },
      { title: "Laporan Koreksi", url: "/attendance/reports/corrections", icon: FileClock, perm: PERMISSIONS.attendance.auditRead },
    ],
  },
  {
    label: "Cuti dan Lembur",
    keywords: ["cuti", "saldo cuti", "penyesuaian saldo", "unggah penyesuaian", "persetujuan", "permohonan", "lembur", "perintah lembur"],
    items: [
      {
        title: "Persetujuan",
        url: "/permohonan/persetujuan",
        icon: ClipboardCheck,
        perm: [PERMISSIONS.permohonan.approve, PERMISSIONS.permohonan.hrStepApprove, PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.hrStepApprove],
      },
      // Not active on the queue: `/permohonan/persetujuan` is its own item.
      { title: "Daftar Permohonan", url: "/permohonan", exclude: ["/permohonan/persetujuan"], icon: FileText, perm: PERMISSIONS.permohonan.read },
      {
        title: "Perintah Lembur",
        url: "/lembur/perintah",
        icon: Clock,
        perm: [PERMISSIONS.overtime.orderCreate, PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.read],
      },
      { title: "Verifikasi Lembur", url: "/lembur/verifikasi", icon: ListChecks, perm: [PERMISSIONS.overtime.verify, PERMISSIONS.overtime.read] },
      { title: "Kerja Hari Libur", url: "/lembur/hari-libur", icon: CalendarCheck, perm: [PERMISSIONS.overtime.holidayWorkValidate, PERMISSIONS.overtime.read] },
      { title: "Saldo Cuti", url: "/cuti/saldo", icon: Wallet, perm: PERMISSIONS.leave.balanceRead },
      { title: "Riwayat Unggah", url: "/cuti/penyesuaian", icon: History, perm: PERMISSIONS.leave.balanceAdjust },
    ],
  },
  {
    label: "Administrasi",
    items: [
      {
        title: "Manajemen User",
        url: "/user",
        icon: Users,
        perm: PERMISSIONS.user.read,
        orActAsStart: true,
      },
      {
        title: "Struktur Organisasi",
        url: "/settings",
        icon: ShieldCheck,
        perm: SYSTEM_ADMIN_PERMS,
      },
      {
        title: "Data Master",
        icon: Database,
        perm: PERMISSIONS.masterData.manage,
        // One submenu per group (BR39). It opens the first tab; the other tabs keep it active.
        items: [
          ...MASTER_DATA_GROUPS.map(({ title, tabs: [first, ...rest] }) => ({
            title,
            url: first.to,
            match: rest.map((tab) => tab.to),
            keywords: [first, ...rest].map((tab) => tab.label),
          })),
          // The leave types have their own pages: the list, the create page, and the edit page (leave ui.md).
          { title: "Jenis Cuti/Izin", url: "/data-master/jenis-cuti", keywords: ["cuti", "izin", "jenis cuti"] },
        ],
      },
      {
        title: "Pengaturan",
        url: "/system-settings",
        keywords: ["pengaturan", "system"],
        icon: SlidersHorizontal,
        perm: PERMISSIONS.settings.read,
      },
      {
        title: "Log Aktivitas",
        url: "/activity-log",
        icon: History,
        perm: PERMISSIONS.activityLog.read,
      },
    ],
  },
];

export function isPathActive(pathname: string, target: string) {
  if (target === "/") return pathname === "/";
  return pathname === target || pathname.startsWith(target + "?") || pathname.startsWith(target + "/");
}

/** True when the location is the redirect target that `activeOn` names. */
export function isActiveOnTarget(item: SidebarItemConfig, pathname: string, search: unknown): boolean {
  return item.activeOn !== undefined && pathname === item.activeOn.path && item.activeOn.search(search);
}

/** Active state of a leaf link: its path (plus `match`), or its `activeOn` target. */
export function isSidebarLeafActive(item: SidebarItemConfig, pathname: string, search: unknown): boolean {
  if (!item.url) return false;
  if (isActiveOnTarget(item, pathname, search)) return true;
  if (item.exclude?.some((e) => isPathActive(pathname, e))) return false;
  return isPathActive(pathname, item.url) || (item.match?.some((m) => isPathActive(pathname, m)) ?? false);
}

/** Predicate supplied by the caller (wraps `usePermissions().hasAny`). */
export type PermPredicate = (perm: PermissionKey | PermissionKey[]) => boolean;

export interface SidebarFilterOptions {
  /** `can_start` of the act-as status: opens items marked `orActAsStart`. */
  canStartActAs?: boolean;
}

function isItemAllowed(item: SidebarItemConfig, can: PermPredicate, options: SidebarFilterOptions): boolean {
  return (
    (item.perm === undefined ||
      can(item.perm) ||
      (item.orActAsStart === true && options.canStartActAs === true)) &&
    (item.allOf === undefined || item.allOf.every((key) => can(key)))
  );
}

/** Drop divider labels that no longer precede any visible link in their section. */
function pruneOrphanLabels(items: SidebarItemConfig[]): SidebarItemConfig[] {
  return items.filter((item, i) => {
    if (!item.label) return true;
    for (let j = i + 1; j < items.length; j++) {
      if (items[j].label) break;
      return true; // a real item follows before the next label
    }
    return false;
  });
}

/**
 * Recursively filter the nav tree by permission. Leaves the user lacks are
 * removed; branches whose children are all removed collapse; orphaned section
 * labels are pruned. Items without a `perm` always pass, so an unannotated tree
 * is returned unchanged.
 */
export function filterSidebarItems(
  items: SidebarItemConfig[],
  can: PermPredicate,
  options: SidebarFilterOptions = {},
): SidebarItemConfig[] {
  const kept: SidebarItemConfig[] = [];

  for (const item of items) {
    if (item.label) {
      kept.push(item);
      continue;
    }
    if (!isItemAllowed(item, can, options)) continue;

    if (item.items?.length) {
      const children = filterSidebarItems(item.items, can, options);
      if (children.some((c) => c.url || c.items?.length)) {
        kept.push({ ...item, items: children });
      }
      continue;
    }
    kept.push(item);
  }

  return pruneOrphanLabels(kept);
}

/** Apply `filterSidebarItems` across every group, dropping any that empty out. */
export function filterSidebarGroups(
  groups: SidebarGroupConfig[],
  can: PermPredicate,
  options: SidebarFilterOptions = {},
): SidebarGroupConfig[] {
  return groups
    .map((group) => ({
      ...group,
      items: filterSidebarItems(group.items, can, options),
    }))
    .filter((group) => group.items.some((i) => i.url || i.items?.length));
}
