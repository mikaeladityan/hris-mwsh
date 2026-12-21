import type { ResponseRoleDTO } from "@hris/shared/rbac/role/role.schema";
import type { ResponseDivisionTreeNodeDTO } from "@hris/shared/rbac/division/division.schema";

/** Collect active division IDs recursively from the tree nodes. */
export function collectActiveDivisionIds(nodes: readonly ResponseDivisionTreeNodeDTO[]): Set<string> {
    const ids = new Set<string>();
    const visit = (list: readonly ResponseDivisionTreeNodeDTO[]) => {
        for (const node of list) {
            ids.add(node.id);
            if (node.children?.length) {
                visit(node.children);
            }
        }
    };
    visit(nodes);
    return ids;
}

/** Filter roles available to copy. Excludes current role, system roles, and hidden division roles. */
export function filterCopyRoleOptions(
    roles: readonly ResponseRoleDTO[],
    currentRoleId: string,
    activeDivisionIds: ReadonlySet<string>,
): ResponseRoleDTO[] {
    return roles.filter(
        (role) =>
            role.id !== currentRoleId &&
            !role.position.is_system &&
            activeDivisionIds.has(role.division.id),
    );
}
