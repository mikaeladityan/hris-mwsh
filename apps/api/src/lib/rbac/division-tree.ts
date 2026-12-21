export type TreeRow = { id: string; parent_id: string | null };
export type TreeNode<T extends TreeRow> = T & { children: Array<TreeNode<T>> };

/** Build a forest. A row whose parent is not in `rows` becomes a root. Input order is kept. */
export function buildTree<T extends TreeRow>(rows: readonly T[]): Array<TreeNode<T>> {
    const nodes: Array<TreeNode<T>> = rows.map((row) => ({ ...row, children: [] }));
    const byId = new Map(nodes.map((node) => [node.id, node]));
    const roots: Array<TreeNode<T>> = [];
    for (const node of nodes) {
        const parent = node.parent_id === null ? undefined : byId.get(node.parent_id);
        if (parent && parent !== node) parent.children.push(node);
        else roots.push(node);
    }
    return roots;
}

/** Ids of every level below `id`. `id` itself is not in the result. Safe on cyclic data. */
export function descendantIds(rows: readonly TreeRow[], id: string): Set<string> {
    const children = new Map<string, string[]>();
    for (const row of rows) {
        if (row.parent_id === null) continue;
        const list = children.get(row.parent_id) ?? [];
        list.push(row.id);
        children.set(row.parent_id, list);
    }
    const result = new Set<string>();
    const stack = [id];
    for (let current = stack.pop(); current !== undefined; current = stack.pop()) {
        for (const child of children.get(current) ?? []) {
            if (child === id || result.has(child)) continue;
            result.add(child);
            stack.push(child);
        }
    }
    return result;
}

/** True when `newParentId` is `id` or one of its descendants. */
export function wouldCreateCycle(rows: readonly TreeRow[], id: string, newParentId: string | null): boolean {
    if (newParentId === null) return false;
    return newParentId === id || descendantIds(rows, id).has(newParentId);
}
