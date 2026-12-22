import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { permissionQueries } from "./permission.queries";
import type { ResponsePermissionItemDTO } from "@/lib/contract-types";

export type PermissionGroup = {
    module: string;
    items: ResponsePermissionItemDTO[];
};

export function groupPermissions(items: ResponsePermissionItemDTO[]): PermissionGroup[] {
    const map = new Map<string, ResponsePermissionItemDTO[]>();
    for (const permission of items) {
        const label = permission.group ?? permission.module;
        const group = map.get(label) ?? [];
        group.push(permission);
        map.set(label, group);
    }
    return Array.from(map, ([module, groupItems]) => ({ module, items: groupItems }));
}

/** Read-only permission catalog, split into display groups for checkbox sections. */
export function usePermissionCatalog() {
    const q = useQuery(permissionQueries.catalog());

    const grouped = useMemo<PermissionGroup[]>(() => {
        return groupPermissions(q.data ?? []);
    }, [q.data]);

    return {
        all: q.data ?? [],
        grouped,
        isLoading: q.isLoading,
        isError: q.isError,
    };
}
