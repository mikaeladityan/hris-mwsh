import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import { useEffect, useRef } from "react";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ApiClientError } from "@/lib/api-error";
import type {
  ImportEnqueuedDTO,
  RequestOrganizationImportExecuteDTO,
  ResponseOrganizationImportPreviewDTO,
} from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { ORGANIZATION_KEY } from "../organization.queries";
import { CONTRACT_TYPE_IMPORT_KEY, contractTypeImportQueries } from "./import.queries";
import * as importService from "./import.service";

// The Jenis Kontrak list reads this lookup (`ui.md` → Import).
const CONTRACT_TYPE_LOOKUP_KEY = [...ORGANIZATION_KEY, "lookup", "contract-types"] as const;

// ── ACTION ────────────────────────────────────────────────────────────────────
/** The review of a file and the start of the run. Errors stay on the mutation: the wizard shows them inline. */
export function useActionContractTypeImport() {
  const setNotif = useSetAtom(notificationAtom);
  const preview = useMutation<ResponseOrganizationImportPreviewDTO, ApiClientError, File>({
    mutationKey: [CONTRACT_TYPE_IMPORT_KEY, "preview"],
    mutationFn: (file) => importService.previewImport(file),
  });
  const execute = useMutation<ImportEnqueuedDTO, ApiClientError, RequestOrganizationImportExecuteDTO>({
    mutationKey: [CONTRACT_TYPE_IMPORT_KEY, "execute"],
    mutationFn: (body) => importService.executeImport(body),
    // The one toast of the wizard (DS-M); an error stays inline.
    onSuccess: () => setNotif({ title: "Jenis Kontrak", message: "Impor dimulai" }),
  });
  return { preview, execute };
}

// ── READ ──────────────────────────────────────────────────────────────────────
/**
 * The status of a run, polled by the query factory. When the run first reaches `completed` or `failed`, the contract
 * type lookup refreshes once for this `import_id`. A `failed` run refreshes too, because earlier chunks are written.
 */
export function useContractTypeImportStatus(importId: string | null) {
  const qc = useQueryClient();
  const scope = useAtomValue(currentUserAtom)?.id ?? "";
  const query = useQuery(contractTypeImportQueries.status(scope, importId));
  const refreshed = useRef(new Set<string>());
  const state = query.data?.state;

  // Not FT05: the effect derives no state and fetches no data. It refreshes the lookup once per `import_id` when the poll
  // first sees a terminal state, as `import-pipeline` → frontend.md → Hooks prescribes (`useRef` guard, FD05).
  useEffect(() => {
    if (!importId || (state !== "completed" && state !== "failed")) return;
    if (refreshed.current.has(importId)) return;
    refreshed.current.add(importId);
    void qc.invalidateQueries({ queryKey: CONTRACT_TYPE_LOOKUP_KEY, type: "all" });
  }, [qc, importId, state]);

  return query;
}
