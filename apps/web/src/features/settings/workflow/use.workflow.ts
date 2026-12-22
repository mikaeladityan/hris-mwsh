import { skipToken, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QuerySettingsWorkflowDTO,
    QuerySettingsWorkflowVersionDTO,
    RequestSettingsWorkflowVersionDTO,
    ResponseSettingsChangeDTO,
} from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsCommandKey, useSettingsScope } from "../settings-keys";
import { workflowQueries } from "./workflow.queries";
import * as workflowService from "./workflow.service";

// ── READ ──────────────────────────────────────────────────────────────────────
export function useWorkflowList(filters: SettingsFeedFilters<QuerySettingsWorkflowDTO>, enabled = true) {
    const options = workflowQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useWorkflowDetail(key: string | undefined, enabled = true) {
    const options = workflowQueries.detail(useSettingsScope(), key ?? "");
    return useQuery({ ...options, queryFn: enabled && key ? options.queryFn : skipToken });
}

export function useWorkflowVersions(
    key: string,
    filters: SettingsFeedFilters<QuerySettingsWorkflowVersionDTO>,
    enabled = true,
) {
    const options = workflowQueries.versions(useSettingsScope(), key, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useWorkflowVersionDetail(key: string, versionId: string | undefined, enabled = true) {
    const options = workflowQueries.versionDetail(useSettingsScope(), key, versionId ?? "");
    return useQuery({ ...options, queryFn: enabled && versionId ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Submit a workflow version. It always opens a pending change. `resetKey` renews the key when the form opens. */
export function useFormWorkflowVersion() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useSettingsCommandKey();

    const create = useMutation<
        ResponseSettingsChangeDTO,
        ApiClientError,
        { key: string; body: Omit<RequestSettingsWorkflowVersionDTO, "idempotency_key"> }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                workflowService.createVersion(vars.key, { ...vars.body, idempotency_key }),
            ),
        onSuccess: () => {
            setNotif({ title: "Ajukan Alur Persetujuan", message: "Perubahan diajukan dan menunggu persetujuan." });
            invalidateKeys(qc, [SETTINGS_KEYS.workflow, SETTINGS_KEYS.approval]);
        },
    });
    return { create, resetKey: commandKey.reset };
}
