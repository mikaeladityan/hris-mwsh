import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useEffect, useRef } from "react";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import type { ApiClientError } from "@/lib/api-error";
import type {
  ImportEnqueuedDTO,
  RequestSettingsImportExecuteDTO,
  ResponseSettingsImportPreviewDTO,
  SettingsImportListDTO,
} from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { MASTER_DATA_DEPENDENTS, useSettingsScope } from "@/features/settings/settings-keys";
import { settingsImportQueries } from "./import.queries";
import * as importService from "./import.service";

// ── ACTION ────────────────────────────────────────────────────────────────────
/** The review of a file and the start of the run. Errors stay on the mutation: the wizard shows them inline. */
export function useActionSettingsImport(list: SettingsImportListDTO) {
  const setNotif = useSetAtom(notificationAtom);
  const preview = useMutation<ResponseSettingsImportPreviewDTO, ApiClientError, File>({
    mutationKey: ["settings.master-data-import", "preview", list],
    mutationFn: (file) => importService.previewImport(list, file),
  });
  const execute = useMutation<ImportEnqueuedDTO, ApiClientError, RequestSettingsImportExecuteDTO>({
    mutationKey: ["settings.master-data-import", "execute", list],
    mutationFn: (body) => importService.executeImport(list, body),
    // The one toast of the wizard (DS-M); an error stays inline.
    onSuccess: () => setNotif({ title: "Data Master", message: "Impor dimulai" }),
  });
  return { preview, execute };
}

// ── READ ──────────────────────────────────────────────────────────────────────
/**
 * The status of a run, polled by the query factory. When the run first reaches `completed` or `failed`, the master data
 * refreshes once for this `import_id` (AC79). A `failed` run refreshes too, because earlier chunks are already written.
 */
export function useSettingsImportStatus(list: SettingsImportListDTO, importId: string | null) {
  const qc = useQueryClient();
  const query = useQuery(settingsImportQueries.status(useSettingsScope(), list, importId));
  const refreshed = useRef(new Set<string>());
  const state = query.data?.state;

  // Not FT05: the effect derives no state and fetches no data. It refreshes the lists once per `import_id` when the poll
  // first sees a terminal state, as `import-pipeline` → frontend.md → Hooks prescribes (`useRef` guard, FD05).
  useEffect(() => {
    if (!importId || (state !== "completed" && state !== "failed")) return;
    if (refreshed.current.has(importId)) return;
    refreshed.current.add(importId);
    invalidateKeys(qc, MASTER_DATA_DEPENDENTS);
  }, [qc, importId, state]);

  return query;
}
