import { useCallback, useState } from "react";
import type { RowSelectionState, Updater } from "@tanstack/react-table";
import { reportSelectionFingerprint, selectedReportIds, type TableReportSelectionContext } from "@/lib/table-report-selection";

export function useTableReportSelection(context: TableReportSelectionContext) {
    const fingerprint = reportSelectionFingerprint(context);
    const [state, setState] = useState<{ fingerprint: string; selection: RowSelectionState }>(() => ({ fingerprint, selection: {} }));
    // Reset during render so report callbacks never capture IDs from the previous context.
    if (state.fingerprint !== fingerprint) setState({ fingerprint, selection: {} });
    const rowSelection = state.fingerprint === fingerprint ? state.selection : {};
    const onRowSelectionChange = useCallback((updater: Updater<RowSelectionState>) => {
        setState((previous) => {
            const current = previous.fingerprint === fingerprint ? previous.selection : {};
            const next = typeof updater === "function" ? updater(current) : updater;
            return { fingerprint, selection: Object.fromEntries(selectedReportIds(next).map((id) => [id, true])) };
        });
    }, [fingerprint]);
    const clearSelection = useCallback(() => setState({ fingerprint, selection: {} }), [fingerprint]);
    const clearSelectionIfCurrent = useCallback((submitted: RowSelectionState) => {
        setState((previous) => previous.fingerprint === fingerprint && previous.selection === submitted
            ? { fingerprint, selection: {} }
            : previous);
    }, [fingerprint]);
    const selectedIds = selectedReportIds(rowSelection);
    return { rowSelection, onRowSelectionChange, selectedIds, selectedCount: selectedIds.length, clearSelection, clearSelectionIfCurrent };
}
