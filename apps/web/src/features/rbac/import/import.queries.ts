import { queryOptions, skipToken } from "@tanstack/react-query";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import * as importService from "./import.service";
import type { RbacImportTarget } from "./import.rules";

export const RBAC_IMPORT_KEY = "rbac.import";

export const rbacImportQueries = {
  // The key carries the signed-in account id as its second part. `importId` is null until the run is queued (FD10).
  status: (scope: string, target: RbacImportTarget, importId: string | null) =>
    queryOptions({
      queryKey: [RBAC_IMPORT_KEY, scope, "status", target, importId],
      queryFn: importId ? () => importService.getImportStatus(target, importId) : skipToken,
      retry: false,
      // 1 s until `completed` or `failed`; stops on 401, 403, and 429 (FS08).
      refetchInterval: (query) => importStatusPollInterval(query.state),
    }),
};
