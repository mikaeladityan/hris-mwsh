import { useCallback, useMemo } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryEmployeeDTO } from "@hris/shared/employee/employee-query.schema";
import {
    issueOnce,
    tokenFreeIssue,
    type AccountLinkBulkResult,
    type AccountLinkIssued,
    type AccountLinkIssuedMeta,
    type AccountLinkIssueVariables,
} from "@/lib/account-link";
import type { ApiClientError } from "@/lib/api-error";
import type { RequestAccountLinkIssueDTO, ResponseAccountLinkPreviewDTO, ResponseOkDTO } from "@/lib/contract-types";
import { EMPLOYEE_KEY, employeeQueries } from "./employee.queries";
import * as employeeService from "./employee.service";
// `useSearch` resolves `from` against the route ID (group included);
// `useNavigate` resolves `from` against the fullPath (group stripped).
const ROUTE_ID = "/(application)/employee/";
const ROUTE_PATH = "/employee/";

/** Page size of the employee list (`employee/ui.md` → List mode, ADR 0026). */
export const EMPLOYEE_LIST_TAKE = 25;

// ── READ ──────────────────────────────────────────────────────────────────────
// Every read waits for its permission key (L073). The API `RequirePerm` stays the authority.

/** The employee list page. Never fetches without `employee:read`. */
export function useEmployeeList(params: QueryEmployeeDTO) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = employeeQueries.list(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.employee.read) ? options.queryFn : skipToken });
}

/** One employee. Never fetches without an id or without `employee:read`. */
export function useEmployeeDetail(id: string | undefined) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = employeeQueries.detail(user?.id ?? "", id ?? "");
    return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.employee.read) ? options.queryFn : skipToken });
}

/** The full status history of one employee. Never fetches without an id or without `employee:read`. */
export function useEmployeeStatusHistory(id: string | undefined) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = employeeQueries.statusHistory(user?.id ?? "", id ?? "");
    return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.employee.read) ? options.queryFn : skipToken });
}

/** The required field names of the create form. Never fetches without `employee:manage`. */
export function useEmployeeFormConfig() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = employeeQueries.formConfig(user?.id ?? "");
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.employee.manage) ? options.queryFn : skipToken });
}

/** The list page with derived totals for the list component. */
export function useEmployeeQuery(params: QueryEmployeeDTO) {
    const q = useEmployeeList(params);
    return {
        items: q.data?.items ?? [],
        total: q.data?.total ?? 0,
        isLoading: q.isLoading,
        isFetching: q.isFetching,
        isError: q.isError,
        refetch: q.refetch,
    };
}

// ── ACTION — account links (AA-BR13, AA-BR15) ─────────────────────────────────
// No hook here shows a toast or an error: the dialog and the page own every message (DS-M07). Each mutation has
// `gcTime: 0`, so a link or a token never stays in the mutation cache after the component that holds it unmounts.
// A result is never a query: it lives in the component state of its caller. No retry: a replay of an issue makes a
// second link, and a link that exists cannot be read again.

/** Make or replace the link of one employee account. Variables: `{}` or the confirmed `replace_link_id`. */
export function useActionAccountLinkIssue(employeeId: string) {
    const qc = useQueryClient();
    // The mutation holds no link: `tokenFreeIssue` hands it to the caller and `mutation.state.data` has none (AA-BR13).
    const mutation = useMutation<AccountLinkIssuedMeta, ApiClientError, AccountLinkIssueVariables<RequestAccountLinkIssueDTO>>({
        mutationKey: ["employee.account-link.issue", employeeId],
        mutationFn: tokenFreeIssue((body) => employeeService.issueAccountLink(employeeId, body)),
        onSuccess: () => qc.invalidateQueries({ queryKey: EMPLOYEE_KEY }),
        gcTime: 0,
        retry: false,
    });
    return {
        mutateAsync: (body: RequestAccountLinkIssueDTO): Promise<AccountLinkIssued> => issueOnce(mutation.mutateAsync, body),
        isPending: mutation.isPending,
    };
}

/** Void the live link. Variables: the `link_id` of the link that the user saw and confirmed. */
export function useActionAccountLinkVoid(employeeId: string) {
    const qc = useQueryClient();
    return useMutation<ResponseOkDTO, ApiClientError, { link_id: string }>({
        mutationKey: ["employee.account-link.void", employeeId],
        mutationFn: ({ link_id }) => employeeService.voidAccountLink(employeeId, link_id),
        onSuccess: () => qc.invalidateQueries({ queryKey: EMPLOYEE_KEY }),
        gcTime: 0,
        retry: false,
    });
}

/**
 * A fresh read of the link facts of one employee account, for the flows that decide from the live state (AA-AC36). It
 * ignores the cache (`staleTime: 0`) and returns the facts only. The caller shows the confirm from this answer.
 */
export function useAccountLinkStateLoader(employeeId: string) {
    const qc = useQueryClient();
    const user = useAtomValue(currentUserAtom);
    return useCallback(async () => {
        const employee = await qc.fetchQuery({ ...employeeQueries.detail(user?.id ?? "", employeeId), staleTime: 0 });
        return {
            link_state: employee.account?.link_state ?? "NONE",
            link_id: employee.account?.link_id ?? null,
            link_expires_at: employee.account?.link_expires_at ?? null,
        };
    }, [qc, user?.id, employeeId]);
}

/** One bulk run. Variables: at most 200 employee ids. The list reads refresh because accounts changed state. */
export function useActionAccountLinkBulk() {
    const qc = useQueryClient();
    return useMutation<AccountLinkBulkResult, ApiClientError, string[]>({
        mutationKey: ["employee.account-link.bulk"],
        mutationFn: (employeeIds) => employeeService.bulkAccountLinks(employeeIds),
        onSuccess: () => qc.invalidateQueries({ queryKey: EMPLOYEE_KEY }),
        gcTime: 0,
        retry: false,
    });
}

/** The preview of the confirm dialog. Variables: the exact ids. A mutation because the caller decides when to ask. */
export function useActionAccountLinkPreview() {
    return useMutation<ResponseAccountLinkPreviewDTO, ApiClientError, string[]>({
        mutationKey: ["employee.account-link.preview"],
        mutationFn: (employeeIds) => employeeService.previewAccountLinks(employeeIds),
        gcTime: 0,
        retry: false,
    });
}

/** "Pilih semua hasil filter". Variables: the filters and the sort of the list. */
export function useActionAccountLinkSelection() {
    return useMutation<Awaited<ReturnType<typeof employeeService.selection>>, ApiClientError, Parameters<typeof employeeService.selection>[0]>({
        mutationKey: ["employee.account-link.selection"],
        mutationFn: (query) => employeeService.selection(query),
        gcTime: 0,
        retry: false,
    });
}

// ── TableState — URL state via TanStack Router (FD04) ─────────────────────────
export function useEmployeeTableState() {
    const navigate = useNavigate({ from: ROUTE_PATH });
    const search = useSearch({ from: ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryEmployeeDTO>) =>
            navigate({
                from: ROUTE_PATH,
                search: (prev: QueryEmployeeDTO) => ({ ...prev, ...next }),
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

    const queryParams = useMemo<QueryEmployeeDTO>(
        () => ({
            take: search.take ?? EMPLOYEE_LIST_TAKE,
            page: search.page ?? 1,
            search: search.search,
            company_id: search.company_id,
            status: search.status,
            division_id: search.division_id,
            location_id: search.location_id,
            account_state: search.account_state,
            sortBy: search.sortBy,
            sortOrder: search.sortOrder,
        }),
        [search],
    );

    return {
        search: searchInput,
        setSearch: setSearchInput,
        queryParams,
        page: queryParams.page ?? 1,
        take: queryParams.take ?? EMPLOYEE_LIST_TAKE,
        setPage: (page: number) => patch({ page }),
        setCompany: (company_id?: string) => patch({ company_id, page: 1 }),
        setStatus: (status?: QueryEmployeeDTO["status"]) => patch({ status, page: 1 }),
        setDivision: (division_id?: string) => patch({ division_id, page: 1 }),
        setLocation: (location_id?: string) => patch({ location_id, page: 1 }),
        setAccountState: (account_state?: QueryEmployeeDTO["account_state"]) => patch({ account_state, page: 1 }),
        setSort: (sortBy?: QueryEmployeeDTO["sortBy"], sortOrder?: QueryEmployeeDTO["sortOrder"]) => patch({ sortBy, sortOrder, page: 1 }),
    };
}
