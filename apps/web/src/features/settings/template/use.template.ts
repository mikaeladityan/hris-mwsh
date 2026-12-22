import { skipToken, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QuerySettingsTemplateDTO,
    QuerySettingsTemplateVersionDTO,
    RequestSettingsTemplateVersionDTO,
    ResponseSettingsChangeDTO,
} from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsCommandKey, useSettingsScope } from "../settings-keys";
import { templateQueries } from "./template.queries";
import * as templateService from "./template.service";

// ── READ ──────────────────────────────────────────────────────────────────────
export function useTemplateList(filters: SettingsFeedFilters<QuerySettingsTemplateDTO>, enabled = true) {
    const options = templateQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useTemplateDetail(key: string | undefined, enabled = true) {
    const options = templateQueries.detail(useSettingsScope(), key ?? "");
    return useQuery({ ...options, queryFn: enabled && key ? options.queryFn : skipToken });
}

export function useTemplateVersions(
    key: string,
    filters: SettingsFeedFilters<QuerySettingsTemplateVersionDTO> = {},
    enabled = true,
) {
    const options = templateQueries.versions(useSettingsScope(), key, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Submit a template version. It always opens a pending change. `resetKey` renews the key when the panel opens. */
export function useFormTemplateVersion() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useSettingsCommandKey();

    const create = useMutation<
        ResponseSettingsChangeDTO,
        ApiClientError,
        { key: string; body: Omit<RequestSettingsTemplateVersionDTO, "idempotency_key"> }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                templateService.createVersion(vars.key, { ...vars.body, idempotency_key }),
            ),
        onSuccess: () => {
            setNotif({ title: "Ajukan Templat", message: "Perubahan diajukan dan menunggu persetujuan." });
            invalidateKeys(qc, [SETTINGS_KEYS.template, SETTINGS_KEYS.approval]);
        },
    });
    return { create, resetKey: commandKey.reset };
}
