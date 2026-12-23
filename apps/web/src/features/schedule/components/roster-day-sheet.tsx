import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { ScheduleBoardEmployeeDTO, ScheduleShiftDTO } from "@/lib/contract-types";
import { cellLabels, MAX_CELL_PERIODS, type Cell } from "../roster-board.cells";

interface Props {
    /** `null` keeps the sheet closed. */
    employee: Pick<ScheduleBoardEmployeeDTO, "id" | "name" | "pattern_type"> | null;
    /** The text of the day, for example "Sen 21/12". */
    dayText: string;
    periods: Cell;
    shifts: readonly ScheduleShiftDTO[];
    areaName: (id: string | null) => string | null;
    onChoose: (periods: Cell) => void;
    onClose: () => void;
}

/**
 * The bottom `Sheet` of the phone day view (UX-Q12): the cell values of the cell menu, and the periods of a split day (BR62). A value
 * replaces the cell; `Tambah Periode` adds a shift after the shifts that the day holds; `Hapus Periode` removes the last one.
 * It saves into the local edit set of the page, not to the server.
 */
export function RosterDaySheet({ employee, dayText, periods, shifts, areaName, onChoose, onClose }: Props) {
    const shiftOnly = periods.length > 0 && periods.every((period) => period.kind === "SHIFT");
    return (
        <Sheet open={employee !== null} onOpenChange={(open) => !open && onClose()}>
            <SheetContent side="bottom">
                <SheetHeader>
                    <SheetTitle>{employee ? employee.name : "Isi sel"}</SheetTitle>
                    <SheetDescription>{`Pilih jadwal untuk ${dayText}.${periods.length > 0 ? ` Sekarang: ${cellLabels(periods, areaName).join(" · ")}.` : ""}`}</SheetDescription>
                </SheetHeader>
                <div className="flex flex-wrap gap-2 p-4">
                    {shifts.map((shift) => (
                        <Button key={shift.code} type="button" variant="outline" onClick={() => onChoose([{ kind: "SHIFT", code: shift.code }])}>
                            {shift.code}
                        </Button>
                    ))}
                    {employee?.pattern_type !== "SHIFT" && (
                        <>
                            <Button type="button" variant="outline" onClick={() => onChoose([{ kind: "MODE", mode: "WFO", areaId: null }])}>
                                WFO
                            </Button>
                            <Button type="button" variant="outline" onClick={() => onChoose([{ kind: "MODE", mode: "WFA", areaId: null }])}>
                                WFA
                            </Button>
                        </>
                    )}
                    <Button type="button" variant="outline" onClick={() => onChoose([{ kind: "OFF" }])}>
                        Libur
                    </Button>
                    <Button type="button" variant="ghost" onClick={() => onChoose([])}>
                        Ikut Pola Kerja
                    </Button>
                </div>
                {shiftOnly && (
                    <div className="space-y-2 border-t border-border p-4">
                        <h3 className="text-xs font-bold uppercase text-muted-foreground">Periode</h3>
                        <div className="flex flex-wrap gap-2">
                            {periods.length < MAX_CELL_PERIODS &&
                                shifts.map((shift) => (
                                    <Button key={`add-${shift.code}`} type="button" variant="outline" size="sm" onClick={() => onChoose([...periods, { kind: "SHIFT", code: shift.code }])}>
                                        {`Tambah ${shift.code}`}
                                    </Button>
                                ))}
                            {periods.length > 1 && (
                                <Button type="button" variant="ghost" size="sm" onClick={() => onChoose(periods.slice(0, -1))}>
                                    Hapus Periode
                                </Button>
                            )}
                        </div>
                    </div>
                )}
            </SheetContent>
        </Sheet>
    );
}
