import { useCallback, useMemo } from "react";
import { skipToken, useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryEmployeeDTO } from "@hris/shared/employee/employee-query.schema";
import { employeeQueries } from "./employee.queries";

// `useSearch` resolves `from` against the route ID (group included);
// `useNavigate` resolves `from` against the fullPath (group stripped).
const ROUTE_ID = "/(application)/employees/";
const ROUTE_PATH = "/employees/";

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
        setSort: (sortBy?: QueryEmployeeDTO["sortBy"], sortOrder?: QueryEmployeeDTO["sortOrder"]) => patch({ sortBy, sortOrder, page: 1 }),
    };
}
