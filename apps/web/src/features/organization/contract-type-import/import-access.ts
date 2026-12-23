import { requirePermission } from "@/features/auth/require-permission";
import type { jotaiStore } from "@/lib/store";
import { PERMISSIONS } from "@/shared/permissions";

/** The guard of `/master-data/import/contract-types` (`organization/ui.md` → Import). Contract types are global: no company key. UX only. */
export function requireContractTypeImportAccess(store: typeof jotaiStore): void {
  requirePermission(store, PERMISSIONS.masterData.manage);
}
