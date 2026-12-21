import type { ColumnPinningState } from "@tanstack/react-table";

export type PinPreference = { left: string[]; right: string[] };
export type PinOffset = { side: "left" | "right"; offset: number };

export function isPinPreference(value: unknown): value is PinPreference {
    return typeof value === "object" && value !== null
        && "left" in value && Array.isArray(value.left)
        && value.left.every((id: unknown) => typeof id === "string")
        && "right" in value && Array.isArray(value.right)
        && value.right.every((id: unknown) => typeof id === "string");
}

export function normalizePinning(pins: ColumnPinningState, orderedIds: string[], selection: boolean): PinPreference {
    const leftIds = new Set(pins.left ?? []);
    const rightIds = new Set(pins.right ?? []);
    const dataIds = [...new Set(orderedIds)].filter((id) => id !== "select");
    return {
        left: [...(selection ? ["select"] : []), ...dataIds.filter((id) => leftIds.has(id))],
        right: dataIds.filter((id) => rightIds.has(id) && !leftIds.has(id)),
    };
}

export function getPinOffsets(pins: PinPreference, visibleIds: string[], widths: ReadonlyMap<string, number>): Map<string, PinOffset> {
    const visible = new Set(visibleIds);
    const result = new Map<string, PinOffset>();
    for (const side of ["left", "right"] as const) {
        const ids = pins[side].filter((id) => visible.has(id));
        let offset = 0;
        for (const id of side === "right" ? [...ids].reverse() : ids) {
            result.set(id, { side, offset });
            offset += widths.get(id) ?? 0;
        }
    }
    return result;
}
