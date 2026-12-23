import { queryOptions, skipToken } from "@tanstack/react-query";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import * as importService from "./import.service";

export const CONTRACT_TYPE_IMPORT_KEY = "organization.contract-type-import";

export const contractTypeImportQueries = {
  // The key carries the signed-in account id as its second part. `importId` is null until the run is queued (FD10).
  status: (scope: string, importId: string | null) =>
    queryOptions({
      queryKey: [CONTRACT_TYPE_IMPORT_KEY, scope, "status", importId],
      queryFn: importId ? () => importService.getImportStatus(importId) : skipToken,
      retry: false,
      // 1 s until `completed` or `failed`; stops on 401, 403, and 429 (FS08).
      refetchInterval: (query) => importStatusPollInterval(query.state),
    }),
};
