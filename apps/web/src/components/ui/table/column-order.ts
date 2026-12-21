import type { ColumnOrderState } from "@tanstack/react-table";

/** One draggable cell of a header row: its id, the leaf ids it covers, and its parent group (leaf rows only). */
export type HeaderRowItem = { value: string; leafIds: string[]; parentId?: string };

/**
 * Applies a drag inside one header row to the full leaf column order. The row items take the slots of
 * their leaves in the current order, in the new sequence, so a group header moves all of its leaves.
 * Columns outside the row (hidden, pinned, `select`) keep their positions. A leaf never leaves its group:
 * a new sequence that moves an item across a parent boundary is ignored.
 */
export function reorderByHeaderRow(order: ColumnOrderState, items: readonly HeaderRowItem[], newSequence: readonly string[]): ColumnOrderState {
    const byValue = new Map(items.map((item) => [item.value, item]));
    const sequence = newSequence.filter((value) => byValue.has(value));
    if (sequence.length !== items.length) return order;
    const parents = items.map((item) => item.parentId ?? "");
    if (sequence.some((value, index) => (byValue.get(value)!.parentId ?? "") !== parents[index])) return order;
    const rowLeaves = new Set(items.flatMap((item) => item.leafIds));
    const movedLeaves = sequence.flatMap((value) => byValue.get(value)!.leafIds);
    if (order.filter((id) => rowLeaves.has(id)).length !== movedLeaves.length) return order;
    let next = 0;
    const result = order.map((id) => (rowLeaves.has(id) ? movedLeaves[next++]! : id));
    return result.join("\u0000") === order.join("\u0000") ? order : result;
}
