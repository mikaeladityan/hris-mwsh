import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import type {
    QueryRoleDTO,
    RequestRoleDTO,
    RequestRolePermissionDTO,
    ResponseRoleDTO,
} from "@hris/shared/rbac/role/role.schema";
import { invalidateKeys, RBAC_KEYS, USER_ROLE_OPTIONS_KEY } from "../rbac-keys";
import { roleQueries } from "./role.queries";
import * as roleService from "./role.service";

// A Role appears in the tree, in the Position role_count and in the user Role dropdown.
const ROLE_STRUCTURE_DEPENDENTS = [RBAC_KEYS.role, RBAC_KEYS.division, RBAC_KEYS.position, USER_ROLE_OPTIONS_KEY] as const;

// ── READ ──────────────────────────────────────────────────────────────────────
export function useRole(id: string | null) {
    const options = roleQueries.detail(id ?? "");
    const q = useQuery({ ...options, queryFn: id ? options.queryFn : skipToken });
    return { role: q.data, isLoading: q.isLoading, isError: q.isError, refetch: q.refetch };
}

export function useRoles(params: QueryRoleDTO, enabled = true) {
    const options = roleQueries.list(params);
    return useQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
export function useFormRole() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    const create = useMutation<ResponseRoleDTO, ApiClientError, RequestRoleDTO>({
        mutationFn: (body) => roleService.create(body),
        onSuccess: (data) => {
            setNotif({ title: "Tambah Jabatan", message: `Jabatan ${data.name} ditambahkan` });
            invalidateKeys(qc, ROLE_STRUCTURE_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal menambah jabatan" }),
    });

    const updatePermissions = useMutation<ResponseRoleDTO, ApiClientError, { id: string; body: RequestRolePermissionDTO }>({
        mutationFn: ({ id, body }) => roleService.updatePermissions(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Hak Akses", message: "Hak akses jabatan diperbarui" });
            invalidateKeys(qc, [RBAC_KEYS.role]);
        },
        onError: (err) => setError({ message: err.message || "Gagal memperbarui hak akses" }),
    });

    return { create, updatePermissions };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
export function useActionRole() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    const remove = useMutation<{ message: string }, ApiClientError, string>({
        mutationFn: (id) => roleService.remove(id),
        onSuccess: () => {
            setNotif({ title: "Hapus Jabatan", message: "Jabatan dihapus" });
            invalidateKeys(qc, ROLE_STRUCTURE_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal menghapus jabatan" }),
    });

    return { remove };
}
