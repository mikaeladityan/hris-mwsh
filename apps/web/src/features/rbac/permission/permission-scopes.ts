import type { ResponsePermissionItemDTO } from "@hris/shared/rbac/permission/permission.schema";

export type PermissionScope = {
    id: string;
    module: string;
    family?: string;
    label: string;
    breadcrumb: readonly string[];
    description?: string;
    writeDescription?: string;
    items: ResponsePermissionItemDTO[];
};

type ScopeDefinition = Omit<PermissionScope, "items"> & { prefixes?: readonly string[]; exact?: readonly string[] };

const SCOPE_DEFINITIONS: readonly ScopeDefinition[] = [
    { id: "master-user", module: "master", family: "user", label: "Master — User", breadcrumb: ["Master", "User"], prefixes: ["master:user:"] },
    { id: "activity-log", module: "activityLog", family: "management", label: "Activity Log", breadcrumb: ["Activity Log", "Management"], prefixes: ["activity_log:"] },
    { id: "user", module: "user", family: "management", label: "User", breadcrumb: ["User", "Management"], prefixes: ["user:"] },
    {
        id: "system-settings", module: "system", label: "System — Pengaturan", breadcrumb: ["System", "Pengaturan"], exact: ["system:settings:manage"],
        description: "Mengubah pengaturan yang berlaku untuk seluruh sistem.",
    },
    { id: "system-management", module: "system", family: "management", label: "System — Management", breadcrumb: ["System", "Management"], prefixes: ["system:"] },
];

const matches = (definition: ScopeDefinition, key: string): boolean =>
    definition.exact?.includes(key) === true || definition.prefixes?.some((prefix) => key.startsWith(prefix)) === true;

export function classifyPermission(item: ResponsePermissionItemDTO): PermissionScope {
    const definition = SCOPE_DEFINITIONS.find((candidate) => matches(candidate, item.key));
    if (definition) return { ...definition, items: [] };
    return {
        id: "unknown",
        module: item.module || "unknown",
        label: "Lainnya",
        breadcrumb: [item.module || "Lainnya", "Lainnya"],
        items: [],
    };
}

export function getPermissionScopes(items: ResponsePermissionItemDTO[]): PermissionScope[] {
    const map = new Map<string, PermissionScope>();
    for (const item of items) {
        const scope = classifyPermission(item);
        const existing = map.get(scope.id);
        if (existing) existing.items.push(item);
        else map.set(scope.id, { ...scope, items: [item] });
    }
    return [...map.values()];
}

export function searchPermissionScopes(scopes: PermissionScope[], search: string): PermissionScope[] {
    const term = search.trim().toLocaleLowerCase();
    if (!term) return scopes;
    return scopes.flatMap((scope) => {
        const items = scope.items.filter((item) => [item.key, item.description].some((value) => value.toLocaleLowerCase().includes(term)));
        return items.length > 0 || scope.label.toLocaleLowerCase().includes(term)
            ? [{ ...scope, items: items.length > 0 ? items : scope.items }]
            : [];
    });
}
