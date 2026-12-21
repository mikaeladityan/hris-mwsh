import { queryOptions } from "@tanstack/react-query";
import * as permissionService from "./permission.service";

export const PERMISSION_KEY = "rbac.permission";

export const permissionQueries = {
    catalog: () =>
        queryOptions({
            queryKey: [PERMISSION_KEY, "catalog"] as const,
            queryFn: () => permissionService.list(),
            staleTime: 10 * 60 * 1000,
        }),
};
