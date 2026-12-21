import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import type {
    RequestDivisionDTO,
    ResponseDivisionDTO,
    ResponseDivisionTreeNodeDTO,
} from "@hris/shared/rbac/division/division.schema";
import { invalidateKeys, RBAC_KEYS, USER_ROLE_OPTIONS_KEY } from "../rbac-keys";
import { divisionQueries } from "./division.queries";
import * as divisionService from "./division.service";

// Division names appear in the tree, in Role names, in account rows and in the user Role dropdown.
const DIVISION_DEPENDENTS = [RBAC_KEYS.division, RBAC_KEYS.role, RBAC_KEYS.account, USER_ROLE_OPTIONS_KEY] as const;
const NO_NODES: ResponseDivisionTreeNodeDTO[] = [];

// ── READ ──────────────────────────────────────────────────────────────────────
export function useDivisionTree() {
    const q = useQuery(divisionQueries.tree());
    return { tree: q.data ?? NO_NODES, isLoading: q.isLoading, isFetching: q.isFetching, isError: q.isError, refetch: q.refetch };
}

const NO_DIVISIONS: ResponseDivisionDTO[] = [];

/** Hidden Divisions; `canManage` gates the request because the API answers 403 without the manage key. */
export function useHiddenDivisions(canManage: boolean) {
    const options = divisionQueries.hidden();
    const q = useQuery({ ...options, queryFn: canManage ? options.queryFn : skipToken });
    return { items: q.data?.items ?? NO_DIVISIONS, isLoading: q.isLoading, isError: q.isError, refetch: q.refetch };
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
export function useFormDivision() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    // Create errors are mapped by the form (field errors) and the dialog (toast).
    const create = useMutation<ResponseDivisionDTO, ApiClientError, RequestDivisionDTO>({
        mutationFn: (body) => divisionService.create(body),
        onSuccess: () => {
            setNotif({ title: "Tambah Divisi", message: "Divisi berhasil ditambahkan" });
            invalidateKeys(qc, DIVISION_DEPENDENTS);
        },
    });

    const update = useMutation<ResponseDivisionDTO, ApiClientError, { id: string; body: Partial<RequestDivisionDTO> }>({
        mutationFn: ({ id, body }) => divisionService.update(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Divisi", message: "Divisi berhasil diperbarui" });
            invalidateKeys(qc, DIVISION_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal memperbarui divisi" }),
    });

    return { create, update };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
export function useActionDivision() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    const hide = useMutation<{ message: string }, ApiClientError, string>({
        mutationFn: (id) => divisionService.changeVisibility(id, "hide"),
        onSuccess: () => {
            setNotif({ title: "Sembunyikan Divisi", message: "Divisi disembunyikan" });
            invalidateKeys(qc, DIVISION_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal menyembunyikan divisi" }),
    });

    const show = useMutation<{ message: string }, ApiClientError, string>({
        mutationFn: (id) => divisionService.changeVisibility(id, "show"),
        onSuccess: () => {
            setNotif({ title: "Tampilkan Divisi", message: "Divisi ditampilkan kembali" });
            invalidateKeys(qc, DIVISION_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal menampilkan divisi" }),
    });

    const hardDelete = useMutation<{ message: string }, ApiClientError, string>({
        mutationFn: (id) => divisionService.hardDelete(id),
        onSuccess: () => {
            setNotif({ title: "Hapus Divisi", message: "Divisi dihapus permanen" });
            invalidateKeys(qc, DIVISION_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal menghapus divisi" }),
    });

    return { hide, show, hardDelete };
}
