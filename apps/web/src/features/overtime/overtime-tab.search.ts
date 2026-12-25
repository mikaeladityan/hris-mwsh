// URL state and wire query of `/lembur/verifikasi` and `/lembur/hari-libur` (overtime ui.md → URL state): `page` and `tab`.
// No tab means `pending` (the default). A value that does not fit is dropped: the route never throws on a bad URL (FD04).
import type { OvertimeListTabDTO } from "@/lib/contract-types";

export const TAB_LIST_TAKE = 25;

export interface TabListSearch {
    page: number;
    tab?: Extract<OvertimeListTabDTO, "done">;
}

export const validateTabListSearch = (search: Record<string, unknown>): TabListSearch => {
    const page = Number(search.page);
    const out: TabListSearch = { page: Number.isInteger(page) && page >= 1 ? page : 1 };
    if (search.tab === "done") out.tab = "done";
    return out;
};

export const toTabListQuery = (search: TabListSearch): { page: number; take: number; tab: OvertimeListTabDTO } => ({
    page: search.page,
    take: TAB_LIST_TAKE,
    tab: search.tab ?? "pending",
});
