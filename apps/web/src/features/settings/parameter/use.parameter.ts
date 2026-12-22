import { skipToken, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QuerySettingsHistoryDTO,
    QuerySettingsImpactDTO,
    QuerySettingsParameterDTO,
    QuerySettingsVersionDTO,
    RequestSettingsVersionCancelDTO,
    RequestSettingsVersionDTO,
    ResponseSettingsChangeDTO,
    ResponseSettingsVersionDTO,
} from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsCommandKey, useSettingsScope } from "../settings-keys";
import { parameterQueries } from "./parameter.queries";
import * as parameterService from "./parameter.service";

type VersionWriteResult = ResponseSettingsVersionDTO | ResponseSettingsChangeDTO;
type WithoutKey<T> = Omit<T, "idempotency_key">;

// A write that answers 202 returns a pending change; a 201 or 200 returns the version.
export const isSettingsChange = (result: VersionWriteResult): result is ResponseSettingsChangeDTO =>
    "target_type" in result;

// A version write also changes the approvals worklist (a sensitive entry starts a pending change).
const VERSION_DEPENDENTS = [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval] as const;

// ── READ ──────────────────────────────────────────────────────────────────────
// Every read takes `enabled` (the screen's permission check) and gates with `skipToken` (FD10).
export function useParameterList(filters: SettingsFeedFilters<QuerySettingsParameterDTO>, enabled = true) {
    const options = parameterQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useParameterDetail(key: string | undefined, enabled = true) {
    const options = parameterQueries.detail(useSettingsScope(), key ?? "");
    return useQuery({ ...options, queryFn: enabled && key ? options.queryFn : skipToken });
}

export function useParameterVersions(key: string, filters: SettingsFeedFilters<QuerySettingsVersionDTO>, enabled = true) {
    const options = parameterQueries.versions(useSettingsScope(), key, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useParameterHistory(filters: SettingsFeedFilters<QuerySettingsHistoryDTO>, enabled = true) {
    const options = parameterQueries.history(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

/** The impact preview. A `null` query keeps it idle until the form holds a complete scope and date. */
export function useParameterImpact(key: string, query: QuerySettingsImpactDTO | null) {
    const options = parameterQueries.impact(useSettingsScope(), key, query ?? { scope_level: "global", effective_from: "" });
    return useQuery({ ...options, queryFn: query ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Create and correct a version. `resetKey` renews the idempotency key when the dialog opens. */
export function useFormParameterVersion() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useSettingsCommandKey();

    // The toast texts are the ones of `ui.md` → States (Success toasts).
    const onSuccess = (saved: string) => (result: VersionWriteResult) => {
        setNotif(
            isSettingsChange(result)
                ? { title: "Ajukan Perubahan", message: "Perubahan diajukan" }
                : { title: "Simpan Versi", message: saved },
        );
        invalidateKeys(qc, VERSION_DEPENDENTS);
    };

    const create = useMutation<VersionWriteResult, ApiClientError, { key: string; body: WithoutKey<RequestSettingsVersionDTO> }>({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) => parameterService.createVersion(vars.key, { ...vars.body, idempotency_key })),
        onSuccess: onSuccess("Versi dijadwalkan"),
    });
    const update = useMutation<
        VersionWriteResult,
        ApiClientError,
        { key: string; versionId: string; body: WithoutKey<RequestSettingsVersionDTO> }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                parameterService.updateVersion(vars.key, vars.versionId, { ...vars.body, idempotency_key }),
            ),
        onSuccess: onSuccess("Versi dikoreksi"),
    });
    return { create, update, resetKey: commandKey.reset };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
export function useActionParameterVersion() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useSettingsCommandKey();

    const cancel = useMutation<
        VersionWriteResult,
        ApiClientError,
        { key: string; versionId: string; body: WithoutKey<RequestSettingsVersionCancelDTO> }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                parameterService.cancelVersion(vars.key, vars.versionId, { ...vars.body, idempotency_key }),
            ),
        onSuccess: (result) => {
            setNotif(
                isSettingsChange(result)
                    ? { title: "Batalkan Versi", message: "Perubahan diajukan" }
                    : { title: "Batalkan Versi", message: "Versi dibatalkan" },
            );
            invalidateKeys(qc, VERSION_DEPENDENTS);
        },
    });
    return { cancel, resetKey: commandKey.reset };
}
