// URL state and wire query of the order list `/lembur/perintah` (overtime ui.md → URL state, Screen design decisions).
// A value that does not fit is dropped: the route never throws on a bad URL (FD04). The URL holds ids, dates, and a page, never
// the text of the search field: a name would reach the history and a shared link (FS11, tofe-r1-s16-F1).
import type { OvertimeDayTypeDTO, OvertimeOrderStatusDTO, QueryOvertimeOrderListDTO } from "@/lib/contract-types";
import { readPageSearch, readPeriodSearch } from "@/lib/list-search";

export const ORDER_LIST_TAKE = 25;
const SEARCH_MIN = 2;
const SEARCH_MAX = 100;
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const STATUSES: readonly OvertimeOrderStatusDTO[] = ["PENDING", "APPROVED", "ACTIVE", "REJECTED", "DECLINED", "CANCELLED", "EXPIRED"];
const DAY_TYPES: readonly OvertimeDayTypeDTO[] = ["WORKDAY", "WEEKLY_REST", "PUBLIC_HOLIDAY"];

export interface OrderListSearch {
    page: number;
    status?: OvertimeOrderStatusDTO;
    employee_id?: string;
    from?: string;
    to?: string;
    day_type?: OvertimeDayTypeDTO;
}

/** `/lembur/perintah`. A period with both ends must be in order and at most 366 days; otherwise both ends drop. */
export const validateOrderListSearch = (search: Record<string, unknown>): OrderListSearch => {
    const out: OrderListSearch = { page: readPageSearch(search).page };
    const status = STATUSES.find((value) => value === search.status);
    const dayType = DAY_TYPES.find((value) => value === search.day_type);
    if (status) out.status = status;
    if (dayType) out.day_type = dayType;
    if (typeof search.employee_id === "string" && GUID.test(search.employee_id)) out.employee_id = search.employee_id;
    return { ...out, ...readPeriodSearch(search) };
};

/** The text of the search field, or null when it is not a search: the API needs 2 to 100 characters. */
export const normalizeSearchText = (value: string): string | null => {
    const text = value.trim();
    return text.length >= SEARCH_MIN && text.length <= SEARCH_MAX ? text : null;
};

/** `searchText` is the text of the search field. It never goes into the URL (FS11). */
export const toOrderListQuery = (search: OrderListSearch, searchText: string | null = null): QueryOvertimeOrderListDTO => ({
    page: search.page,
    take: ORDER_LIST_TAKE,
    ...(searchText ? { search: searchText } : {}),
    ...(search.status ? { status: search.status } : {}),
    ...(search.employee_id ? { employee_id: search.employee_id } : {}),
    ...(search.from ? { from: search.from } : {}),
    ...(search.to ? { to: search.to } : {}),
    ...(search.day_type ? { day_type: search.day_type } : {}),
});

/** The filters of the dialog. The period counts once; the search field is not a dialog filter. */
export const countOrderFilters = (search: OrderListSearch): number =>
    [search.status, search.day_type, search.employee_id, search.from ?? search.to].filter(Boolean).length;
