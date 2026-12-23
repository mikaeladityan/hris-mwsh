import type { QueryScheduleCycleListDTO } from "@/lib/contract-types";

const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export interface CycleListSearch {
    page: number;
    search?: string;
    location_id?: string;
    /** `aktif` or `nonaktif`; no value shows both. */
    status?: "aktif" | "nonaktif";
}

/** The URL state of `/schedule/cycles` (ui.md → List state in the URL). A value that does not fit is dropped. */
export const validateCycleListSearch = (search: Record<string, unknown>): CycleListSearch => {
    const page = Number(search.page);
    return {
        page: Number.isInteger(page) && page >= 1 ? page : 1,
        ...(typeof search.search === "string" && search.search.trim() !== "" ? { search: search.search.slice(0, 100) } : {}),
        ...(typeof search.location_id === "string" && GUID.test(search.location_id) ? { location_id: search.location_id } : {}),
        ...(search.status === "aktif" || search.status === "nonaktif" ? { status: search.status } : {}),
    };
};

export const toCycleListQuery = (search: CycleListSearch, take: number): QueryScheduleCycleListDTO => ({
    page: search.page,
    take,
    ...(search.search ? { search: search.search } : {}),
    ...(search.location_id ? { location_id: search.location_id } : {}),
    ...(search.status ? { active: search.status === "aktif" } : {}),
});
