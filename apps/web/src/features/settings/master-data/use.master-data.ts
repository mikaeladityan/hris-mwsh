import { skipToken, useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type {
    QuerySettingsCompanyDTO,
    QuerySettingsLocationDTO,
    QuerySettingsReferenceItemDTO,
    RequestSettingsCompanyCreateDTO,
    RequestSettingsCompanyUpdateDTO,
    RequestSettingsLocationCreateDTO,
    RequestSettingsLocationUpdateDTO,
    RequestSettingsReferenceItemCreateDTO,
    RequestSettingsReferenceItemUpdateDTO,
    ResponseSettingsCompanyDTO,
    ResponseSettingsLocationDTO,
    ResponseSettingsReferenceItemDTO,
} from "@/lib/contract-types";
import { errorAtom, notificationAtom } from "@/shared/store";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import type { SettingsFeedFilters } from "../settings-feed";
import { MASTER_DATA_DEPENDENTS, useSettingsCommandKey, useSettingsScope } from "../settings-keys";
import { inUseMessage, referenceObject, savedMessage } from "./master-data.labels";
import { masterDataQueries } from "./master-data.queries";
import * as masterDataService from "./master-data.service";

type WithoutKey<T> = Omit<T, "idempotency_key">;

// ── READ ──────────────────────────────────────────────────────────────────────
export function useCompanyList(filters: SettingsFeedFilters<QuerySettingsCompanyDTO>, enabled = true) {
    const options = masterDataQueries.companies(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useLocationList(filters: SettingsFeedFilters<QuerySettingsLocationDTO>, enabled = true) {
    const options = masterDataQueries.locations(useSettingsScope(), filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useReferenceItemList(
    kind: string,
    filters: SettingsFeedFilters<QuerySettingsReferenceItemDTO>,
    enabled = true,
) {
    const options = masterDataQueries.items(useSettingsScope(), kind, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Create and edit master data. `resetKey` renews the idempotency key of a create when the panel opens. */
export function useFormMasterData() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useSettingsCommandKey();
    // The toast text is the one of `ui.md` → States (Success toasts).
    const saved = (message: string) => {
        setNotif({ title: "Data Master", message });
        invalidateKeys(qc, MASTER_DATA_DEPENDENTS);
    };

    // 409 (duplicate code), 422, and 403 are mapped by the form.
    const createCompany = useMutation<ResponseSettingsCompanyDTO, ApiClientError, WithoutKey<RequestSettingsCompanyCreateDTO>>({
        mutationFn: (body) =>
            commandKey.send(body, (idempotency_key) => masterDataService.createCompany({ ...body, idempotency_key })),
        onSuccess: () => saved("Perusahaan ditambahkan"),
    });
    const updateCompany = useMutation<
        ResponseSettingsCompanyDTO,
        ApiClientError,
        { id: string; body: RequestSettingsCompanyUpdateDTO }
    >({
        mutationFn: ({ id, body }) => masterDataService.updateCompany(id, body),
        onSuccess: (_row, { body }) => saved(savedMessage("Perusahaan", body.active)),
    });
    const createLocation = useMutation<ResponseSettingsLocationDTO, ApiClientError, WithoutKey<RequestSettingsLocationCreateDTO>>({
        mutationFn: (body) =>
            commandKey.send(body, (idempotency_key) => masterDataService.createLocation({ ...body, idempotency_key })),
        onSuccess: () => saved("Lokasi ditambahkan"),
    });
    const updateLocation = useMutation<
        ResponseSettingsLocationDTO,
        ApiClientError,
        { id: string; body: RequestSettingsLocationUpdateDTO }
    >({
        mutationFn: ({ id, body }) => masterDataService.updateLocation(id, body),
        onSuccess: (_row, { body }) => saved(savedMessage("Lokasi", body.active)),
    });
    const createItem = useMutation<
        ResponseSettingsReferenceItemDTO,
        ApiClientError,
        { kind: string; body: WithoutKey<RequestSettingsReferenceItemCreateDTO> }
    >({
        mutationFn: (vars) =>
            commandKey.send(vars, (idempotency_key) =>
                masterDataService.createItem(vars.kind, { ...vars.body, idempotency_key }),
            ),
        onSuccess: (_row, { kind }) => saved(`${referenceObject(kind)} ditambahkan`),
    });
    const updateItem = useMutation<
        ResponseSettingsReferenceItemDTO,
        ApiClientError,
        { kind: string; id: string; body: RequestSettingsReferenceItemUpdateDTO }
    >({
        mutationFn: ({ kind, id, body }) => masterDataService.updateItem(kind, id, body),
        onSuccess: (_row, { kind, body }) => saved(savedMessage(referenceObject(kind), body.active)),
    });
    return { createCompany, updateCompany, createLocation, updateLocation, createItem, updateItem, resetKey: commandKey.reset };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** Delete. A 409 (the row is in use) arrives as a toast. */
export function useActionMasterData() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();
    const done = (object: string) => () => {
        setNotif({ title: "Data Master", message: `${object} dihapus` });
        invalidateKeys(qc, MASTER_DATA_DEPENDENTS);
    };
    // A 409 means a version or another record uses the item (BR31): the toast says to deactivate it.
    const failed = (object: string) => (err: ApiClientError) =>
        setError({ message: err.status === 409 ? inUseMessage(object) : err.message || `Gagal menghapus ${object.toLowerCase()}` });

    const removeCompany = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => masterDataService.removeCompany(id),
        onSuccess: done("Perusahaan"),
        onError: failed("Perusahaan"),
    });
    const removeLocation = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => masterDataService.removeLocation(id),
        onSuccess: done("Lokasi"),
        onError: failed("Lokasi"),
    });
    const removeItem = useMutation<void, ApiClientError, { kind: string; id: string }>({
        mutationFn: ({ kind, id }) => masterDataService.removeItem(kind, id),
        onSuccess: (_void, { kind }) => done(referenceObject(kind))(),
        onError: (err, { kind }) => failed(referenceObject(kind))(err),
    });
    return { removeCompany, removeLocation, removeItem };
}
