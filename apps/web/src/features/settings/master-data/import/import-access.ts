import { notFound } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import type { SettingsImportListDTO } from "@/lib/contract-types";
import type { jotaiStore } from "@/lib/store";
import { PERMISSIONS } from "@/shared/permissions";
import { isImportList } from "./import.rules";

/**
 * The guard of `/master-data/import/$list` (`settings/ui.md` → Import, permission matrix). UX only; the API decides (AC88).
 * Companies also need `company:access:all`, like the manual create. Each `requirePermission` call needs its key, so two calls
 * need both. An unknown list is not found, after the permission check as `requireMasterDataList` does (AC57).
 */
export function requireSettingsImportAccess(store: typeof jotaiStore, list: string): SettingsImportListDTO {
  requirePermission(store, PERMISSIONS.masterData.manage);
  if (list === "companies") requirePermission(store, PERMISSIONS.company.accessAll);
  if (!isImportList(list)) throw notFound();
  return list;
}
