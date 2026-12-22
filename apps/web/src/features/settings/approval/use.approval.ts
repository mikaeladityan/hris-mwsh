import { skipToken, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QuerySettingsChangeDTO,
    RequestSettingsChangeApproveDTO,
    RequestSettingsChangeRejectDTO,
    ResponseSettingsChangeDetailDTO,
} from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import type { SettingsFeedFilters } from "../settings-feed";
import { SETTINGS_KEYS, useSettingsCommandKey, useSettingsScope } from "../settings-keys";
import { approvalQueries } from "./approval.queries";
import * as approvalService from "./approval.service";

type WithoutKey<T> = Omit<T, "idempotency_key">;

// An approved change applies a version, a workflow version, or a template version.
const APPROVE_DEPENDENTS = [
    SETTINGS_KEYS.approval,
    SETTINGS_KEYS.parameter,
    SETTINGS_KEYS.workflow,
    SETTINGS_KEYS.template,
] as const;

// ── READ ──────────────────────────────────────────────────────────────────────
export function useApprovalList(filters: SettingsFeedFilters<QuerySettingsChangeDTO>, enabled = true) {
    const options = approvalQueries.list(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useApprovalDetail(changeId: string | undefined, enabled = true) {
    const options = approvalQueries.detail(useSettingsScope(), changeId ?? "");
    return useQuery({ ...options, queryFn: enabled && changeId ? options.queryFn : skipToken });
}

/** The count of one tab. Polls every 60 s while the screen is mounted. */
export function useApprovalCount(filters: SettingsFeedFilters<QuerySettingsChangeDTO>, enabled = true) {
    const options = approvalQueries.count(useSettingsScope(), filters);
    return useQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** Approve and reject. `resetKey` renews the idempotency key when the dialog opens. */
export function useActionApproval() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useSettingsCommandKey();

    // 401 (wrong password), 429, and 409 are mapped by the dialog.
    const approve = useMutation<
        ResponseSettingsChangeDetailDTO,
        ApiClientError,
        { changeId: string; body: WithoutKey<RequestSettingsChangeApproveDTO> }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                approvalService.approve(vars.changeId, { ...vars.body, idempotency_key }),
            ),
        onSuccess: () => {
            setNotif({ title: "Setujui Perubahan", message: "Perubahan disetujui" });
            invalidateKeys(qc, APPROVE_DEPENDENTS);
        },
    });
    const reject = useMutation<
        ResponseSettingsChangeDetailDTO,
        ApiClientError,
        { changeId: string; body: WithoutKey<RequestSettingsChangeRejectDTO> }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                approvalService.reject(vars.changeId, { ...vars.body, idempotency_key }),
            ),
        onSuccess: () => {
            setNotif({ title: "Tolak Perubahan", message: "Perubahan ditolak" });
            invalidateKeys(qc, [SETTINGS_KEYS.approval]);
        },
    });
    return { approve, reject, resetKey: commandKey.reset };
}
