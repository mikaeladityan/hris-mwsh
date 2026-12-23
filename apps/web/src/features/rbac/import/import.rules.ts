import type { ApiPath } from "@/lib/api-paths";

/** The rbac import targets (BR9). Each target has its own four contract paths and its own key (BR12). */
export const RBAC_IMPORT_TARGETS = ["divisions", "positions"] as const;
export type RbacImportTarget = (typeof RBAC_IMPORT_TARGETS)[number];

export function isRbacImportTarget(value: string | null | undefined): value is RbacImportTarget {
  return (RBAC_IMPORT_TARGETS as readonly string[]).includes(value ?? "");
}

/** The fixed map from a target to its contract paths. The file route is no proxy for any other path (plan N6). */
export const RBAC_IMPORT_PATHS = {
  divisions: {
    preview: "/api/app/rbac/divisions/import/preview",
    template: "/api/app/rbac/divisions/import/template",
  },
  positions: {
    preview: "/api/app/rbac/positions/import/preview",
    template: "/api/app/rbac/positions/import/template",
  },
} as const satisfies Record<RbacImportTarget, { preview: ApiPath; template: ApiPath }>;

/** The BFF file route of the rbac import: POST uploads the file, GET downloads the template. The query `target` names the list. */
export const RBAC_IMPORT_FILE_ROUTE = "/api/files/rbac-import";

export const rbacImportFileUrl = (target: RbacImportTarget): string => `${RBAC_IMPORT_FILE_ROUTE}?target=${target}`;
