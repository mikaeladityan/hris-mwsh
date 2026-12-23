import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import { useEffect, useRef } from "react";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ApiClientError } from "@/lib/api-error";
import type { ImportEnqueuedDTO, RequestRbacImportExecuteDTO, ResponseRbacImportPreviewDTO } from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { invalidateKeys, RBAC_KEYS } from "../rbac-keys";
import type { RbacImportTarget } from "./import.rules";
import { RBAC_IMPORT_KEY, rbacImportQueries } from "./import.queries";
import * as importService from "./import.service";

// The division tree and the position list (`ui.md` → Import). A position shows its division, so both refresh for either target.
const IMPORT_DEPENDENTS = [RBAC_KEYS.division, RBAC_KEYS.position] as const;

// ── ACTION ────────────────────────────────────────────────────────────────────
/** The review of a file and the start of the run. Errors stay on the mutation: the wizard shows them inline. */
export function useActionRbacImport(target: RbacImportTarget) {
  const setNotif = useSetAtom(notificationAtom);
  const preview = useMutation<ResponseRbacImportPreviewDTO, ApiClientError, File>({
    mutationKey: [RBAC_IMPORT_KEY, "preview", target],
    mutationFn: (file) => importService.previewImport(target, file),
  });
  const execute = useMutation<ImportEnqueuedDTO, ApiClientError, RequestRbacImportExecuteDTO>({
    mutationKey: [RBAC_IMPORT_KEY, "execute", target],
    mutationFn: (body) => importService.executeImport(target, body),
    // The one toast of the wizard (DS-M); an error stays inline.
    onSuccess: () => setNotif({ title: "Struktur Organisasi", message: "Impor dimulai" }),
  });
  return { preview, execute };
}

// ── READ ──────────────────────────────────────────────────────────────────────
/**
 * The status of a run, polled by the query factory. When the run first reaches `completed` or `failed`, the division
 * tree and the position list refresh once for this `import_id`. A `failed` run refreshes too: earlier chunks are written.
 */
export function useRbacImportStatus(target: RbacImportTarget, importId: string | null) {
  const qc = useQueryClient();
  const scope = useAtomValue(currentUserAtom)?.id ?? "";
  const query = useQuery(rbacImportQueries.status(scope, target, importId));
  const refreshed = useRef(new Set<string>());
  const state = query.data?.state;

  // Not FT05: the effect derives no state and fetches no data. It refreshes the tree and the list once per `import_id` when
  // the poll first sees a terminal state, as `import-pipeline` → frontend.md → Hooks prescribes (`useRef` guard, FD05).
  useEffect(() => {
    if (!importId || (state !== "completed" && state !== "failed")) return;
    if (refreshed.current.has(importId)) return;
    refreshed.current.add(importId);
    invalidateKeys(qc, IMPORT_DEPENDENTS);
  }, [qc, importId, state]);

  return query;
}
