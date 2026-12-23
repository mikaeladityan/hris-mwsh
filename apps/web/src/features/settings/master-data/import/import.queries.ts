import { queryOptions, skipToken } from "@tanstack/react-query";
import type { SettingsImportListDTO } from "@/lib/contract-types";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import * as importService from "./import.service";

export const SETTINGS_IMPORT_KEY = "settings.master-data-import";

export const settingsImportQueries = {
  // The key carries the signed-in account id as its second part (FS02). `importId` is null until the run is queued (FD10).
  status: (scope: string, list: SettingsImportListDTO, importId: string | null) =>
    queryOptions({
      queryKey: [SETTINGS_IMPORT_KEY, scope, "status", list, importId],
      queryFn: importId ? () => importService.getImportStatus(list, importId) : skipToken,
      retry: false,
      // 1 s until `completed` or `failed`; stops on 401, 403, and 429 (FS08).
      refetchInterval: (query) => importStatusPollInterval(query.state),
    }),
};
