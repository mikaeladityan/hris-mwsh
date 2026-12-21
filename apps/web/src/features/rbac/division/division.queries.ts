import { queryOptions } from "@tanstack/react-query";
import { RBAC_KEYS } from "../rbac-keys";
import * as divisionService from "./division.service";

export const divisionQueries = {
    tree: () =>
        queryOptions({
            queryKey: [...RBAC_KEYS.division, "tree"] as const,
            queryFn: () => divisionService.tree(),
            staleTime: 30_000,
        }),
    // Hidden Divisions for the restore list (#114); the API refuses it without system:division:manage.
    hidden: () =>
        queryOptions({
            queryKey: [...RBAC_KEYS.division, "hidden"] as const,
            queryFn: () => divisionService.list({ visibility: "hidden", take: 100 }),
            staleTime: 30_000,
        }),
};
