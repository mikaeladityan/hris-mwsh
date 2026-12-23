import { Undo2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import type { ScheduleShiftDTO } from "@/lib/contract-types";
import type { PaletteValue } from "../roster-board.cells";

/** The id of a chip in the toggle group. `null` means no chip: select mode. */
export const chipId = (value: PaletteValue): string => {
    if (value.kind === "SHIFT") return `shift:${value.code}`;
    if (value.kind === "MODE") return value.mode;
    return value.kind;
};

const NO_AREA = "none";

interface Props {
    shifts: readonly ScheduleShiftDTO[];
    areas: readonly { id: string; name: string }[];
    value: PaletteValue | null;
    /** The Area WFA of the WFA chip; it stays when the chip changes (ui.md → Palette). */
    areaId: string | null;
    canUndo: boolean;
    disabled: boolean;
    onChange: (value: PaletteValue | null) => void;
    onAreaChange: (areaId: string | null) => void;
    onUndo: () => void;
}

/**
 * One chip for each shift of the roster, WFO, WFA, Libur, and the eraser `Ikut Pola Kerja`. No chip means select mode (ui.md → Palette).
 * Without a shift list (BR50) the shift chips are absent.
 */
export function RosterPalette({ shifts, areas, value, areaId, canUndo, disabled, onChange, onAreaChange, onUndo }: Props) {
    const chips: { value: PaletteValue; label: string }[] = [
        ...shifts.map((shift) => ({ value: { kind: "SHIFT", code: shift.code } as PaletteValue, label: shift.code })),
        { value: { kind: "MODE", mode: "WFO", areaId: null }, label: "WFO" },
        { value: { kind: "MODE", mode: "WFA", areaId }, label: "WFA" },
        { value: { kind: "OFF" }, label: "Libur" },
        { value: { kind: "FOLLOW" }, label: "Ikut Pola Kerja" },
    ];
    const selected = value ? chipId(value) : "";
    return (
        <div className="flex flex-wrap items-center gap-3" role="group" aria-label="Palet jadwal">
            <ToggleGroup
                type="single"
                variant="outline"
                size="sm"
                value={selected}
                disabled={disabled}
                className="flex-wrap"
                aria-label="Nilai sel"
                onValueChange={(next) => onChange(chips.find((chip) => chipId(chip.value) === next)?.value ?? null)}
            >
                {chips.map((chip) => (
                    <ToggleGroupItem key={chipId(chip.value)} value={chipId(chip.value)} className="min-w-12 flex-none px-3">
                        {chip.label}
                    </ToggleGroupItem>
                ))}
            </ToggleGroup>
            {areas.length > 0 && (
                <Select value={areaId ?? NO_AREA} onValueChange={(next) => onAreaChange(next === NO_AREA ? null : next)} disabled={disabled}>
                    <SelectTrigger className="h-9 w-48" aria-label="Area WFA">
                        <SelectValue placeholder="Area WFA" />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value={NO_AREA}>Tanpa Area</SelectItem>
                        {areas.map((area) => (
                            <SelectItem key={area.id} value={area.id}>
                                {area.name}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
            )}
            <Button type="button" variant="outline" size="sm" onClick={onUndo} disabled={disabled || !canUndo}>
                <Undo2 aria-hidden className="size-4" /> Urungkan
            </Button>
        </div>
    );
}
