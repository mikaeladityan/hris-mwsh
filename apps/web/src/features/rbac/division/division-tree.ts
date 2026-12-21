import type {
    ResponseDivisionTreeNodeDTO,
    ResponseDivisionTreeRoleDTO,
} from "@hris/shared/rbac/division/division.schema";

export type DivisionNode = ResponseDivisionTreeNodeDTO;
export type DivisionRole = ResponseDivisionTreeRoleDTO;

export type FlatDivision = {
    id: string;
    name: string;
    slug: string;
    parent_id: string | null;
    depth: number;
    /** Division names from the root to this Division. */
    path: string[];
};

export type ChartNode = {
    id: string;
    name: string;
    slug: string;
    parent_id: string | null;
    depth: number;
    roles: DivisionRole[];
    /** Accounts in this Division's own Roles. */
    accountCount: number;
    childCount: number;
    descendantCount: number;
    collapsed: boolean;
    /** Empty when `collapsed`. */
    children: ChartNode[];
};

export type TreeMatch = {
    nodes: DivisionNode[];
    divisionIds: Set<string>;
    roleIds: Set<string>;
};

const normalize = (value: string) => value.trim().toLocaleLowerCase("id");

export function flattenTree(nodes: readonly DivisionNode[], depth = 0, parentPath: readonly string[] = []): FlatDivision[] {
    return nodes.flatMap((node) => {
        const path = [...parentPath, node.name];
        return [
            { id: node.id, name: node.name, slug: node.slug, parent_id: node.parent_id, depth, path },
            ...flattenTree(node.children, depth + 1, path),
        ];
    });
}

export function findDivision(nodes: readonly DivisionNode[], id: string): DivisionNode | undefined {
    for (const node of nodes) {
        if (node.id === id) return node;
        const hit = findDivision(node.children, id);
        if (hit) return hit;
    }
    return undefined;
}

export function findRole(nodes: readonly DivisionNode[], roleId: string): { role: DivisionRole; division: DivisionNode } | undefined {
    for (const node of nodes) {
        const role = node.roles.find((candidate) => candidate.id === roleId);
        if (role) return { role, division: node };
        const hit = findRole(node.children, roleId);
        if (hit) return hit;
    }
    return undefined;
}

export function divisionPath(nodes: readonly DivisionNode[], id: string): string[] {
    return flattenTree(nodes).find((division) => division.id === id)?.path ?? [];
}

const descendantIds = (node: DivisionNode): string[] =>
    node.children.flatMap((child) => [child.id, ...descendantIds(child)]);

/**
 * Parent choices for a Division: every Division in the tree except the Division itself
 * and its descendants (a cycle). The tree holds active Divisions only, so hidden ones never appear.
 */
export function validParentOptions(nodes: readonly DivisionNode[], divisionId: string | null): { value: string; label: string }[] {
    const self = divisionId ? findDivision(nodes, divisionId) : undefined;
    const excluded = new Set(self ? [self.id, ...descendantIds(self)] : []);
    return flattenTree(nodes)
        .filter((division) => !excluded.has(division.id))
        .map((division) => ({ value: division.id, label: division.path.join(" / ") }));
}

const rankKey = (role: DivisionRole): number =>
    role.position.is_system ? -1 : role.position.rank ?? Number.MAX_SAFE_INTEGER;

/** System Roles first, then Position rank (1 = highest), then Positions without rank, then name. */
export function sortRoles(roles: readonly DivisionRole[]): DivisionRole[] {
    return [...roles].sort((a, b) => rankKey(a) - rankKey(b) || a.position.name.localeCompare(b.position.name, "id"));
}

/**
 * Keep a Division when its name matches, one of its Roles matches (Role name, Position name,
 * or a Role id from the account search), or a descendant is kept. Ancestors stay so the path is visible.
 */
export function filterTree(nodes: readonly DivisionNode[], term: string, extraRoleIds: ReadonlySet<string> = new Set()): TreeMatch {
    const query = normalize(term);
    const divisionIds = new Set<string>();
    const roleIds = new Set<string>();
    if (!query) return { nodes: [...nodes], divisionIds, roleIds };

    const visit = (node: DivisionNode): DivisionNode | null => {
        const selfMatch = normalize(node.name).includes(query);
        if (selfMatch) divisionIds.add(node.id);
        const roleMatch = node.roles.filter((role) =>
            normalize(role.name).includes(query) || normalize(role.position.name).includes(query) || extraRoleIds.has(role.id));
        roleMatch.forEach((role) => roleIds.add(role.id));
        const children = node.children.map(visit).filter((child): child is DivisionNode => child !== null);
        return selfMatch || roleMatch.length > 0 || children.length > 0 ? { ...node, children } : null;
    };

    return { nodes: nodes.map(visit).filter((node): node is DivisionNode => node !== null), divisionIds, roleIds };
}

/** Ids of every Division that has sub-divisions ("Lipat semua"). */
export function collapsibleIds(nodes: readonly DivisionNode[]): Set<string> {
    return new Set(flattenTree(nodes).filter((division) => (findDivision(nodes, division.id)?.children.length ?? 0) > 0).map((division) => division.id));
}

export function toggleCollapsed(collapsed: ReadonlySet<string>, id: string): Set<string> {
    const next = new Set(collapsed);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    return next;
}

/** Layout data for the canvas and the mobile list. */
export function toChartNodes(nodes: readonly DivisionNode[], collapsed: ReadonlySet<string>, depth = 0): ChartNode[] {
    return nodes.map((node) => {
        const isCollapsed = collapsed.has(node.id) && node.children.length > 0;
        return {
            id: node.id,
            name: node.name,
            slug: node.slug,
            parent_id: node.parent_id,
            depth,
            roles: sortRoles(node.roles),
            accountCount: node.roles.reduce((sum, role) => sum + role.account_count, 0),
            childCount: node.children.length,
            descendantCount: descendantIds(node).length,
            collapsed: isCollapsed,
            children: isCollapsed ? [] : toChartNodes(node.children, collapsed, depth + 1),
        };
    });
}
