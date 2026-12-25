// URL state and wire query of the order list `/lembur/perintah` (overtime ui.md → URL state, Screen design decisions).
// A value that does not fit is dropped: the route never throws on a bad URL (FD04). The URL holds ids, dates, and a page, never
// the text of the search field: a name would reach the history and a shared link (FS11, tofe-r1-s16-F1).
import { readPageSearch } from "@/lib/list-search";
import type { OvertimeDayTypeDTO, OvertimeOrderStatusDTO, QueryOvertimeOrderListDTO } from "@/lib/contract-types";

export const ORDER_LIST_TAKE = 25;
/** The API refuses a period longer than 366 days. */
const PERIOD_MAX_DAYS = 366;
const SEARCH_MIN = 2;
const SEARCH_MAX = 100;
const DAY_MS = 86_400_000;
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const DATE = /^\d{4}-\d{2}-\d{2}$/;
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

/** The time of a calendar date at 00:00 UTC, or null when the text is not a real date. */
function dateTime(value: unknown): number | null {
    if (typeof value !== "string" || !DATE.test(value)) return null;
    const time = Date.parse(`${value}T00:00:00Z`);
    return Number.isNaN(time) || new Date(time).toISOString().slice(0, 10) !== value ? null : time;
}

/** `/lembur/perintah`. A period with both ends must be in order and at most 366 days; otherwise both ends drop. */
export const validateOrderListSearch = (search: Record<string, unknown>): OrderListSearch => {
    const out: OrderListSearch = { page: readPageSearch(search).page };
    const status = STATUSES.find((value) => value === search.status);
    const dayType = DAY_TYPES.find((value) => value === search.day_type);
    if (status) out.status = status;
    if (dayType) out.day_type = dayType;
    if (typeof search.employee_id === "string" && GUID.test(search.employee_id)) out.employee_id = search.employee_id;
    const from = dateTime(search.from);
    const to = dateTime(search.to);
    const reversed = from !== null && to !== null && (from > to || (to - from) / DAY_MS + 1 > PERIOD_MAX_DAYS);
    if (!reversed) {
        if (from !== null) out.from = search.from as string;
        if (to !== null) out.to = search.to as string;
    }
    return out;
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
