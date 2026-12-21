import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { permissionQueries } from "./permission.queries";
import type { ResponsePermissionItemDTO } from "@hris/shared/rbac/permission/permission.schema";

export type PermissionGroup = {
    module: string;
    items: ResponsePermissionItemDTO[];
};

const INVENTORY_SUB = [
    ["inventory:issuance-channel:", "Inventory — Issuance Channel"],
] as const;

function moduleLabel(perm: ResponsePermissionItemDTO): string {
    if (perm.module !== "inventory") return perm.module;
    for (const [prefix, label] of INVENTORY_SUB) {
        if (perm.key.startsWith(prefix)) return label;
    }
    return perm.module;
}

export function groupPermissions(items: ResponsePermissionItemDTO[]): PermissionGroup[] {
    const map = new Map<string, ResponsePermissionItemDTO[]>();
    for (const permission of items) {
        const label = permission.group ?? moduleLabel(permission);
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
