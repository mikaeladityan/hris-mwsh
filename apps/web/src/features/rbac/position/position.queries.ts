import { queryOptions } from "@tanstack/react-query";
import type { QueryPositionDTO } from "@hris/shared/rbac/position/position.schema";
import { RBAC_KEYS } from "../rbac-keys";
import * as positionService from "./position.service";

export const positionQueries = {
    list: (params: QueryPositionDTO = {}) =>
        queryOptions({
            queryKey: [...RBAC_KEYS.position, "list", params] as const,
            queryFn: () => positionService.list(params),
            staleTime: 30_000,
        }),
};
