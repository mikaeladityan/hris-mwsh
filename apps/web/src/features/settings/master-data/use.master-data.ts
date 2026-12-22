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
import { MASTER_DATA_DEPENDENTS, useSettingsCommandKey } from "../settings-keys";
import { masterDataQueries } from "./master-data.queries";
import * as masterDataService from "./master-data.service";

type WithoutKey<T> = Omit<T, "idempotency_key">;

// ── READ ──────────────────────────────────────────────────────────────────────
export function useCompanyList(filters: SettingsFeedFilters<QuerySettingsCompanyDTO>, enabled = true) {
    const options = masterDataQueries.companies(filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useLocationList(filters: SettingsFeedFilters<QuerySettingsLocationDTO>, enabled = true) {
    const options = masterDataQueries.locations(filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

export function useReferenceItemList(
    kind: string,
    filters: SettingsFeedFilters<QuerySettingsReferenceItemDTO>,
    enabled = true,
) {
    const options = masterDataQueries.items(kind, filters);
    return useInfiniteQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Create and edit master data. `resetKey` renews the idempotency key of a create when the panel opens. */
export function useFormMasterData() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const commandKey = useSettingsCommandKey();
    const saved = (title: string, message: string) => () => {
        setNotif({ title, message });
        invalidateKeys(qc, MASTER_DATA_DEPENDENTS);
    };

    // 409 (duplicate code), 422, and 403 are mapped by the form.
    const createCompany = useMutation<ResponseSettingsCompanyDTO, ApiClientError, WithoutKey<RequestSettingsCompanyCreateDTO>>({
        mutationFn: (body) =>
            commandKey.send(body, (idempotency_key) => masterDataService.createCompany({ ...body, idempotency_key })),
        onSuccess: saved("Tambah Perusahaan", "Perusahaan berhasil ditambahkan."),
    });
    const updateCompany = useMutation<
        ResponseSettingsCompanyDTO,
        ApiClientError,
        { id: string; body: RequestSettingsCompanyUpdateDTO }
    >({
        mutationFn: ({ id, body }) => masterDataService.updateCompany(id, body),
        onSuccess: saved("Ubah Perusahaan", "Perusahaan berhasil diperbarui."),
    });
    const createLocation = useMutation<ResponseSettingsLocationDTO, ApiClientError, WithoutKey<RequestSettingsLocationCreateDTO>>({
        mutationFn: (body) =>
            commandKey.send(body, (idempotency_key) => masterDataService.createLocation({ ...body, idempotency_key })),
        onSuccess: saved("Tambah Lokasi", "Lokasi berhasil ditambahkan."),
    });
    const updateLocation = useMutation<
        ResponseSettingsLocationDTO,
        ApiClientError,
        { id: string; body: RequestSettingsLocationUpdateDTO }
    >({
        mutationFn: ({ id, body }) => masterDataService.updateLocation(id, body),
        onSuccess: saved("Ubah Lokasi", "Lokasi berhasil diperbarui."),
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
        onSuccess: saved("Tambah Data", "Data berhasil ditambahkan."),
    });
    const updateItem = useMutation<
        ResponseSettingsReferenceItemDTO,
        ApiClientError,
        { kind: string; id: string; body: RequestSettingsReferenceItemUpdateDTO }
    >({
        mutationFn: ({ kind, id, body }) => masterDataService.updateItem(kind, id, body),
        onSuccess: saved("Ubah Data", "Data berhasil diperbarui."),
    });
    return { createCompany, updateCompany, createLocation, updateLocation, createItem, updateItem, resetKey: commandKey.reset };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/** Delete. A 409 (the row is in use) arrives as a toast. */
export function useActionMasterData() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();
    const done = (title: string, message: string) => () => {
        setNotif({ title, message });
        invalidateKeys(qc, MASTER_DATA_DEPENDENTS);
    };

    const removeCompany = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => masterDataService.removeCompany(id),
        onSuccess: done("Hapus Perusahaan", "Perusahaan dihapus."),
        onError: (err) => setError({ message: err.message || "Gagal menghapus perusahaan" }),
    });
    const removeLocation = useMutation<void, ApiClientError, string>({
        mutationFn: (id) => masterDataService.removeLocation(id),
        onSuccess: done("Hapus Lokasi", "Lokasi dihapus."),
        onError: (err) => setError({ message: err.message || "Gagal menghapus lokasi" }),
    });
    const removeItem = useMutation<void, ApiClientError, { kind: string; id: string }>({
        mutationFn: ({ kind, id }) => masterDataService.removeItem(kind, id),
        onSuccess: done("Hapus Data", "Data dihapus."),
        onError: (err) => setError({ message: err.message || "Gagal menghapus data" }),
    });
    return { removeCompany, removeLocation, removeItem };
}
