import { useCallback, useMemo } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { errorAtom, notificationAtom } from "@/shared/store";
import type { ApiClientError } from "@/lib/api-error";
import { FetchError } from "@/lib/utils/error";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { roleOptionQueries, userQueries } from "./user.queries";
import * as userService from "./user.service";
import { invalidateKeys, RBAC_KEYS } from "@/features/rbac/rbac-keys";
import {
    issueOnce,
    tokenFreeIssue,
    type AccountLinkIssued,
    type AccountLinkIssuedMeta,
    type AccountLinkIssueVariables,
} from "@/lib/account-link";
import type {
    RequestAccountLinkIssueDTO,
    RequestUserCreateDTO,
    RequestUserProfileDTO,
    RequestUserRoleDTO,
    RequestUserStatusDTO,
    ResponseOkDTO,
    ResponseRoleOptionDTO,
    ResponseUserDTO,
} from "@/lib/contract-types";
import type { QueryUserDTO } from "./user.schema";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import { USER_DETAIL_KEY } from "./user.queries";

// `useSearch` resolves `from` against the route ID (group included);
// `useNavigate` resolves `from` against the fullPath (group stripped).
const ROUTE_ID = "/(application)/user/";
const ROUTE_PATH = "/user/";

// A new account or a Role change moves account counts in the RBAC chart, Role sheets and RBAC account lists.
const RBAC_ACCOUNT_VIEWS = [RBAC_KEYS.division, RBAC_KEYS.role, RBAC_KEYS.account] as const;

// 6.1 READ
export function useUserList(params: QueryUserDTO = {}) {
    return useQuery(userQueries.list(params));
}

export function useUserDetail(id: string) {
    return useQuery(userQueries.detail(id));
}

// 6.2 WRITE — create + update profile
export function useFormUser(id?: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const invalidate = () => qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });

    const create = useMutation<ResponseUserDTO, ApiClientError, RequestUserCreateDTO>({
        mutationFn: (body) => userService.create(body),
        onSuccess: () => {
            setNotif({ title: "Tambah User", message: "User berhasil dibuat" });
            invalidate();
            invalidateKeys(qc, RBAC_ACCOUNT_VIEWS);
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const updateProfile = useMutation<ResponseUserDTO, ApiClientError, RequestUserProfileDTO>({
        mutationFn: (body) => {
            if (!id) throw new Error("id required");
            return userService.updateProfile(id, body);
        },
        onSuccess: () => {
            setNotif({ title: "Update Profil", message: "Profil berhasil diperbarui" });
            if (id) qc.invalidateQueries({ queryKey: [USER_DETAIL_KEY, id], type: "all" });
            invalidate();
        },
        onError: (err) => setErr({ message: err.message }),
    });

    return { create, updateProfile };
}

// 6.3 ACTION — changeRole, changeStatus, hardDelete
export function useActionUser(id: string) {
    const setErr = useSetAtom(errorAtom);
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const invalidate = () => {
        qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });
        qc.invalidateQueries({ queryKey: [USER_DETAIL_KEY, id], type: "all" });
    };

    const changeRole = useMutation<ResponseUserDTO, ApiClientError, RequestUserRoleDTO>({
        mutationFn: (body) => userService.changeRole(id, body),
        onSuccess: () => {
            setNotif({ title: "Ganti Jabatan", message: "Jabatan berhasil diubah" });
            invalidate();
            invalidateKeys(qc, RBAC_ACCOUNT_VIEWS);
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const changeStatus = useMutation<ResponseUserDTO, ApiClientError, RequestUserStatusDTO>({
        mutationFn: (body) => userService.changeStatus(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Status", message: "Status berhasil diubah" });
            invalidate();
        },
        onError: (err) => setErr({ message: err.message }),
    });

    const hardDelete = useMutation<{ message: string }, ApiClientError, void>({
        mutationFn: () => userService.hardDelete(id),
        onSuccess: () => {
            setNotif({ title: "Hapus Permanen", message: "User dihapus secara permanen" });
            invalidate();
        },
        onError: (err) => FetchError(err, setErr),
    });

    return { changeRole, changeStatus, hardDelete };
}

// 6.3b ACTION — account link of an account with no employee (AA-BR13). The dialog owns every message (DS-M07), so these
// hooks show no toast. `gcTime: 0` drops the mutation, and the link with it, when the dialog unmounts. No retry: a
// replay makes a second link and the first cannot be read again.
export function useActionAccountLinkIssue(id: string) {
    const qc = useQueryClient();
    // The mutation holds no link: `tokenFreeIssue` hands it to the caller and `mutation.state.data` has none (AA-BR13).
    const mutation = useMutation<AccountLinkIssuedMeta, ApiClientError, AccountLinkIssueVariables<RequestAccountLinkIssueDTO>>({
        mutationKey: ["user.access-link.issue", id],
        mutationFn: tokenFreeIssue((body) => userService.issueAccessLink(id, body)),
        onSuccess: () => {
            void qc.invalidateQueries({ queryKey: USER_LIST_KEY });
            void qc.invalidateQueries({ queryKey: [USER_DETAIL_KEY, id] });
        },
        gcTime: 0,
        retry: false,
    });
    return {
        mutateAsync: (body: RequestAccountLinkIssueDTO): Promise<AccountLinkIssued> => issueOnce(mutation.mutateAsync, body),
        isPending: mutation.isPending,
    };
}

/** Void the live link. Variables: the `link_id` of the link that the administrator saw and confirmed. */
export function useActionAccountLinkVoid(id: string) {
    const qc = useQueryClient();
    return useMutation<ResponseOkDTO, ApiClientError, { link_id: string }>({
        mutationKey: ["user.access-link.void", id],
        mutationFn: ({ link_id }) => userService.voidAccessLink(id, link_id),
        onSuccess: () => {
            void qc.invalidateQueries({ queryKey: USER_LIST_KEY });
            void qc.invalidateQueries({ queryKey: [USER_DETAIL_KEY, id] });
        },
        gcTime: 0,
        retry: false,
    });
}

/**
 * A fresh read of the link facts of one account (UA-AC8). The list row has no `link_id`, so the row actions read the
 * detail first and ignore the cache (`staleTime: 0`). It returns the facts only.
 */
export function useAccountLinkStateLoader(id: string) {
    const qc = useQueryClient();
    return useCallback(async () => {
        const user = await qc.fetchQuery({ ...userQueries.detail(id), staleTime: 0 });
        return {
            link_state: user.link_state ?? "NONE",
            link_id: user.link_id ?? null,
            link_expires_at: user.link_expires_at ?? null,
        };
    }, [qc, id]);
}

// 6.4 TableState — URL state via TanStack Router
export function useUserTableState() {
    const navigate = useNavigate({ from: ROUTE_PATH });
    const search = useSearch({ from: ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryUserDTO>) =>
            navigate({
                from: ROUTE_PATH,
                search: (prev: QueryUserDTO) => ({ ...prev, ...next }),
            }),
        [navigate],
    );

    const commitSearch = useCallback(
        (value: string) => {
            void patch({ search: value || undefined, page: 1 });
        },
        [patch],
    );
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);

    const queryParams = useMemo<QueryUserDTO>(
        () => ({
            take: search.take ?? 25,
            page: search.page ?? 1,
            search: search.search,
            role_id: search.role_id,
            status: search.status,
            without_company: search.without_company,
        }),
        [search],
    );

    return {
        search: searchInput,
        setSearch: setSearchInput,
        status: search.status,
        roleId: search.role_id,
        withoutCompany: search.without_company,
        page: search.page ?? 1,
        take: search.take ?? 25,
        queryParams,
        setPage: (p: number) => patch({ page: p }),
        setPageSize: (t: number) => patch({ take: t, page: 1 }),
        setStatus: (s?: QueryUserDTO["status"]) => patch({ status: s, page: 1 }),
        setRole: (rid?: string) => patch({ role_id: rid, page: 1 }),
        /** The filter "Tanpa perusahaan"; `undefined` drops the URL param. */
        setWithoutCompany: (on?: boolean) => patch({ without_company: on || undefined, page: 1 }),
    };
}

// 6.5 Query-wrapper — bundle list + derived totals for the page consumer
export function useUserQuery(params: QueryUserDTO) {
    const q = useUserList(params);
    return {
        items: q.data?.items ?? [],
        total: q.data?.total ?? 0,
        isLoading: q.isLoading,
        isFetching: q.isFetching,
        isError: q.isError,
        refetch: q.refetch,
    };
}

export type ToRoleSelectOptionsOptions = {
    excludeSystem?: boolean;
};

export const toRoleSelectOptions = (
    items: readonly ResponseRoleOptionDTO[],
    options?: ToRoleSelectOptionsOptions,
): { value: string; label: string }[] => {
    const filtered = options?.excludeSystem ? items.filter((role) => !role.is_system) : items;
    return filtered.map((role) => ({ value: role.id, label: role.name }));
};

export type UseRoleOptionsOptions = ToRoleSelectOptionsOptions;

/** Role dropdown options `{ value, label }` for `SelectForm` / `SelectFilter`. */
export function useRoleOptions(options?: UseRoleOptionsOptions) {
    const { data, isLoading } = useQuery(roleOptionQueries.options());
    return { options: toRoleSelectOptions(data ?? [], options), isLoading };
}
