import { queryOptions } from "@tanstack/react-query";
import type { QueryEmployeeDTO } from "@hris/shared/employee/employee-query.schema";
import * as employeeService from "./employee.service";

export const EMPLOYEE_KEY = ["employee"] as const;

/** `staleTime` of the list and the detail reads (`employee/ui.md` → List mode). */
export const EMPLOYEE_LIST_STALE_TIME = 30_000;

// Employee rows hold personal data and are company-scoped: the key carries the signed-in account id, so a later
// session in the same tab never reads rows that an earlier account loaded (FS02). Invalidation by the root still works.
export const employeeQueries = {
    list: (accountScope: string, params: QueryEmployeeDTO) =>
        queryOptions({
            queryKey: [...EMPLOYEE_KEY, accountScope, "list", params] as const,
            queryFn: () => employeeService.list(params),
            staleTime: EMPLOYEE_LIST_STALE_TIME,
        }),
    detail: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...EMPLOYEE_KEY, accountScope, "detail", id] as const,
            queryFn: () => employeeService.detail(id),
            staleTime: EMPLOYEE_LIST_STALE_TIME,
        }),
    statusHistory: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...EMPLOYEE_KEY, accountScope, "status-history", id] as const,
            queryFn: () => employeeService.statusHistory(id),
            staleTime: EMPLOYEE_LIST_STALE_TIME,
        }),
    formConfig: (accountScope: string) =>
        queryOptions({
            queryKey: [...EMPLOYEE_KEY, accountScope, "form-config"] as const,
            queryFn: () => employeeService.formConfig(),
            staleTime: EMPLOYEE_LIST_STALE_TIME,
        }),
};
