import { arrayMove } from "@dnd-kit/sortable";
import type { RequestPositionOrderDTO } from "@hris/shared/rbac/position/position.schema";

type Ranked = { id: string };

/** Move `activeId` to the index of `overId` (drag end). Unknown or equal ids keep the order. */
export function moveRank(ids: readonly string[], activeId: string, overId: string): string[] {
    const from = ids.indexOf(activeId);
    const to = ids.indexOf(overId);
    if (from < 0 || to < 0 || from === to) return [...ids];
    return arrayMove([...ids], from, to);
}

/** Apply a draft id order to the server list. Removed ids drop out; new items go last. */
export function orderByIds<T extends Ranked>(items: readonly T[], ids: readonly string[] | null): T[] {
    if (!ids) return [...items];
    const byId = new Map(items.map((item) => [item.id, item] as const));
    const ordered = ids.flatMap((id) => {
        const item = byId.get(id);
        return item ? [item] : [];
    });
    const seen = new Set(ordered.map((item) => item.id));
    return [...ordered, ...items.filter((item) => !seen.has(item.id))];
}

export function isOrderChanged(original: readonly Ranked[], current: readonly Ranked[]): boolean {
    return original.length !== current.length || original.some((item, index) => item.id !== current[index]?.id);
}

export function orderPayload(items: readonly Ranked[]): RequestPositionOrderDTO {
    return { ids: items.map((item) => item.id) };
}
