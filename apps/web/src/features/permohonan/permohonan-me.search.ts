// URL state of the own screens (permohonan ui.md → List state in the URL). A value that does not fit is dropped: the route never
// throws on a bad URL (FD04).
import type { PermohonanStatusDTO } from "@/lib/contract-types";

const CHIP_STATUSES: readonly PermohonanStatusDTO[] = ["PENDING", "APPROVED", "REJECTED"];
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export interface MeListSearch {
    status?: PermohonanStatusDTO;
}
export interface CreateSearch {
    /** The id of the rejected request that this form resubmits. */
    ulang?: string;
}

/** `/me/permohonan`: the status chip. No chip is "Semua". */
export const validateMeListSearch = (search: Record<string, unknown>): MeListSearch => {
    const status = CHIP_STATUSES.find((value) => value === search.status);
    return status ? { status } : {};
};

/** `/me/permohonan/baru`. */
export const validateCreateSearch = (search: Record<string, unknown>): CreateSearch =>
    typeof search.ulang === "string" && GUID.test(search.ulang) ? { ulang: search.ulang } : {};
