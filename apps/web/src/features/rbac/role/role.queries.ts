import { queryOptions } from "@tanstack/react-query";
import type { QueryRoleDTO } from "@hris/shared/rbac/role/role.schema";
import { RBAC_KEYS } from "../rbac-keys";
import * as roleService from "./role.service";

export const roleQueries = {
    list: (params: QueryRoleDTO = {}) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.role, "list", params] as const,
            queryFn: () => roleService.list(params),
            staleTime: 30_000,
        }),
    detail: (id: string) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.role, "detail", id] as const,
            queryFn: () => roleService.detail(id),
            staleTime: 0,
        }),
};
