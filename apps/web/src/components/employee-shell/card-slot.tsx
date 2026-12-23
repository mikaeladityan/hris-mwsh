import { Children, type ReactNode } from "react";

/** The most rows the slot shows (ui.md → Employee shell; announcement BR29). */
export const CARD_SLOT_MAX_ROWS = 5;

interface EmployeeCardSlotProps {
    /** One child per row. Another module fills the slot; this component only keeps its place. */
    children?: ReactNode;
}

/**
 * The card slot above the day cards of "Jadwal Saya". It renders at most five rows and nothing at all while it is
 * empty, so an empty slot takes no space (ui.md → Jadwal Saya).
 */
export function EmployeeCardSlot({ children }: EmployeeCardSlotProps) {
    const rows = Children.toArray(children).slice(0, CARD_SLOT_MAX_ROWS);
    if (rows.length === 0) return null;
    return (
        <section aria-label="Informasi" data-testid="employee-card-slot" className="flex flex-col gap-2 empty:hidden">
            {rows}
        </section>
    );
}
