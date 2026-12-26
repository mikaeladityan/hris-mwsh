import type { EnumNameAliases } from "./enum-parity.ts";

// Documented intentional FE-only surfaces (no spec tag by design).
// Additions require review — this is the only escape hatch from --strict.
export const FE_ALLOWLIST: readonly string[] = [
  "(application)/account", // Profil Saya of an account without employee_id: the `me` components at /account (schedule BR30, L567)
  "(application)/cuti", // Cuti backoffice screens of the leave module; the URL name is Indonesian (time off plan FE1, L567)
  "(application)/lembur", // Lembur backoffice screens of the overtime module; the URL name is Indonesian (time off plan FE1, L567)
  "(application)/master-data", // Data Master screens of the settings and organization modules (L567)
  "(application)/settings", // pure UI page (renders rbac settings) — no data module
  "(application)/system-settings", // Settings module UI; `/settings` is Struktur Organisasi (L567)
  "features/dashboard", // HRIS welcome page; reads the user module KPIs, no spec tag
  "features/home", // Beranda of the employee shell (schedule BR64); shows data of auth, attendance, and announcement
];

// Spec schema name → database enum name, where `normalizeName` cannot pair them.
// Without an alias the spec enum is never compared with its database enum.
export const ENUM_NAME_ALIASES: EnumNameAliases = {
  LogActivity: "LogActivities", // spec schema LogActivity, database type "LogActivities"
};
