// URL state of the own overtime tab (overtime ui.md → URL state): the chip. No chip means `Semua` (the default `all`).
// A value that does not fit is dropped: the route never throws on a bad URL (FD04).
import type { OvertimeOwnChipDTO } from "@/lib/contract-types";

const CHIPS: readonly OvertimeOwnChipDTO[] = ["to_accept", "active", "done"];

export interface MeOrderSearch {
    chip?: OvertimeOwnChipDTO;
}

/** `/me/permohonan/lembur`. */
export const validateMeOrderSearch = (search: Record<string, unknown>): MeOrderSearch => {
    const chip = CHIPS.find((value) => value === search.chip);
    return chip ? { chip } : {};
};
