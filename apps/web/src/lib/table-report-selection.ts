import type { RowSelectionState } from "@tanstack/react-table";

export interface TableReportSelectionContext {
    actor: string | number | null;
    dataset: string;
    query: object;
}

const presentationKeys = new Set(["page", "take", "sortBy", "sortOrder", "columns"]);

function canonical(value: unknown): unknown {
    if (value instanceof Date) return value.toISOString();
    if (Array.isArray(value)) return value.map(canonical);
    if (value !== null && typeof value === "object") {
        return Object.fromEntries(Object.entries(value).filter(([, item]) => item !== undefined)
            .sort(([left], [right]) => left.localeCompare(right))
            .map(([key, item]) => [key, canonical(item)]));
    }
    return value;
}

export function reportSelectionFingerprint(context: TableReportSelectionContext): string {
    const filters = Object.fromEntries(Object.entries(context.query).filter(([key]) => !presentationKeys.has(key)));
    return JSON.stringify(canonical({ actor: context.actor, dataset: context.dataset, filters }));
}

export function selectedReportIds(selection: RowSelectionState): string[] {
    return Object.keys(selection).filter((id) => selection[id] === true).sort();
}
