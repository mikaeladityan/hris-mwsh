import { useState } from "react";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerField } from "@/components/ui/form/date-picker";
import type { ResponseScheduleBoardDTO } from "@/lib/contract-types";
import { newAttemptKey } from "../attempt-key";
import { addDays } from "../roster-fill.logic";
import { useActionScheduleRosterFill } from "../use.schedule-roster-fill";

interface Props {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    board: ResponseScheduleBoardDTO;
    locationId: string;
    /** Edits that are not saved: the copy replaces the local cells, so it asks to save or discard first (ui.md). */
    dirty: boolean;
    /** The rows in view with a filter: the copy replaces only them (BR60). */
    scopeEmployeeIds?: readonly string[];
    onDone: () => void;
}

/**
 * `Salin dari Minggu Lain` (BR56, AC119): the source period defaults to the previous one. A copy of a board with no roster creates the Konsep
 * with the copied cells (BR54); a copy into a saved Konsep replaces its entries (with a filter, only the rows in view).
 */
export function RosterCopyDialog({ open, onOpenChange, board, locationId, dirty, scopeEmployeeIds, onDone }: Props) {
    const { copy, copyFirst } = useActionScheduleRosterFill();
    const [source, setSource] = useState<string | null>(null);
    const chosen = source ?? addDays(board.period_start, -(Math.round((Date.parse(board.period_end) - Date.parse(board.period_start)) / 86_400_000) + 1));
    const [attempt] = useState(newAttemptKey);

    return (
        <ConfirmDialog
            open={open}
            onOpenChange={(next) => {
                onOpenChange(next);
                if (!next) setSource(null);
            }}
            title="Salin dari Minggu Lain"
            description={dirty ? "Ada perubahan yang belum disimpan. Simpan atau buang perubahan dulu, lalu salin." : "Pilih tanggal awal minggu sumber. Sel yang sudah ada diganti."}
            confirmLabel="Salin"
            isPending={copy.isPending || copyFirst.isPending}
            confirmDisabled={dirty || chosen === ""}
            onConfirm={async () => {
                const done =
                    board.id === null || board.row_version === null
                        ? await copyFirst.mutateAsync({ location_id: locationId, period_start: board.period_start, copy_previous: true, source_period_start: chosen, idempotency_key: attempt.keyFor({ locationId, period: board.period_start, chosen }) }).catch(() => null)
                        : await copy
                              .mutateAsync({
                                  id: board.id,
                                  body: {
                                      row_version: board.row_version,
                                      source_period_start: chosen,
                                      ...(scopeEmployeeIds?.length
                                          ? { scope_employee_ids: [...scopeEmployeeIds], scope_versions: scopeEmployeeIds.map((id) => ({ employee_id: id, version: board.employee_versions[id] ?? "" })) }
                                          : {}),
                                  },
                              })
                              .catch(() => null);
                if (done) {
                    attempt.reset();
                    onOpenChange(false);
                    onDone();
                }
            }}
        >
            <div className="space-y-1.5">
                <span className="block text-xs font-bold text-muted-foreground">Minggu sumber</span>
                <DatePickerField aria-label="Minggu sumber" value={chosen} onChange={setSource} />
            </div>
        </ConfirmDialog>
    );
}
