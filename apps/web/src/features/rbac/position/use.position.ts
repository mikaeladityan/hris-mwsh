import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import type {
    QueryPositionDTO,
    RequestPositionDTO,
    RequestPositionOrderDTO,
    ResponsePositionDTO,
} from "@hris/shared/rbac/position/position.schema";
import { apiErrorCode, POSITION_ORDER_STALE } from "../rbac-error";
import { invalidateKeys, RBAC_KEYS, USER_ROLE_OPTIONS_KEY } from "../rbac-keys";
import { positionQueries } from "./position.queries";
import * as positionService from "./position.service";

// Position name, rank and cross-division flag appear in the tree, Role names, account rows and user Role options.
const POSITION_DEPENDENTS = [RBAC_KEYS.position, RBAC_KEYS.division, RBAC_KEYS.role, RBAC_KEYS.account, USER_ROLE_OPTIONS_KEY] as const;
const RANK_DEPENDENTS = [RBAC_KEYS.position, RBAC_KEYS.division, RBAC_KEYS.role] as const;
const NO_POSITIONS: ResponsePositionDTO[] = [];

// ── READ ──────────────────────────────────────────────────────────────────────
export function usePositions(params: QueryPositionDTO = {}) {
    const q = useQuery(positionQueries.list(params));
    return { positions: q.data ?? NO_POSITIONS, isLoading: q.isLoading, isFetching: q.isFetching, isError: q.isError, refetch: q.refetch };
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
export function useFormPosition() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    const create = useMutation<ResponsePositionDTO, ApiClientError, RequestPositionDTO>({
        mutationFn: (body) => positionService.create(body),
        onSuccess: (data) => {
            setNotif({ title: "Tambah Posisi", message: `Posisi ${data.name} ditambahkan di urutan terakhir` });
            invalidateKeys(qc, [RBAC_KEYS.position]);
        },
        onError: (err) => setError({ message: err.message || "Gagal menambah posisi" }),
    });

    const update = useMutation<ResponsePositionDTO, ApiClientError, { id: string; body: Partial<RequestPositionDTO> }>({
        mutationFn: ({ id, body }) => positionService.update(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Posisi", message: "Posisi berhasil diperbarui" });
            invalidateKeys(qc, POSITION_DEPENDENTS);
        },
        onError: (err) => setError({ message: err.message || "Gagal memperbarui posisi" }),
    });

    return { create, update };
}

// ── ACTION ────────────────────────────────────────────────────────────────────
export function useActionPositionOrder() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    const saveOrder = useMutation<void, ApiClientError, RequestPositionOrderDTO>({
        mutationFn: (body) => positionService.saveOrder(body),
        onSuccess: () => {
            setNotif({ title: "Urutan Rank", message: "Urutan rank posisi disimpan" });
            invalidateKeys(qc, RANK_DEPENDENTS);
        },
        onError: (err) => {
            if (apiErrorCode(err) === POSITION_ORDER_STALE) {
                setError({ message: "Daftar posisi sudah berubah. Urutan dimuat ulang, silakan atur lagi." });
                invalidateKeys(qc, [RBAC_KEYS.position]);
                return;
            }
            setError({ message: err.message || "Gagal menyimpan urutan rank" });
        },
    });

    return { saveOrder };
}

export function useActionPosition() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();

    const remove = useMutation<{ message: string }, ApiClientError, string>({
        mutationFn: (id) => positionService.remove(id),
        onSuccess: () => {
            setNotif({ title: "Hapus Posisi", message: "Posisi dihapus" });
            invalidateKeys(qc, [RBAC_KEYS.position]);
        },
        onError: (err) => setError({ message: err.message || "Gagal menghapus posisi" }),
    });

    return { remove };
}
