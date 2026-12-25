// URL state and wire query of `/lembur/verifikasi` and `/lembur/hari-libur` (overtime ui.md → URL state): `page` and `tab`.
// No tab means `pending` (the default). A value that does not fit is dropped: the route never throws on a bad URL (FD04).
import type { OvertimeListTabDTO, QueryOvertimeHolidayWorkListDTO, QueryOvertimeRealizationListDTO } from "@/lib/contract-types";
import { readPageSearch } from "@/lib/list-search";

export const TAB_LIST_TAKE = 25;

export interface TabListSearch {
    page: number;
    tab?: Extract<OvertimeListTabDTO, "done">;
}

export const validateTabListSearch = (search: Record<string, unknown>): TabListSearch => {
    const out: TabListSearch = { page: readPageSearch(search).page };
    if (search.tab === "done") out.tab = "done";
    return out;
};

// Both list operations take the same query; the compile check fails when the contract of one of them moves apart (FT02).
export const toTabListQuery = (search: TabListSearch): QueryOvertimeRealizationListDTO & QueryOvertimeHolidayWorkListDTO => ({
    page: search.page,
    take: TAB_LIST_TAKE,
    tab: search.tab ?? "pending",
});
