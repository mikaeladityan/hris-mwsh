// URL state and wire query of the HR list `/permohonan` (permohonan ui.md → HR list, List state in the URL).
// A value that does not fit is dropped: the route never throws on a bad URL (FD04).
import type { PermohonanKindDTO, PermohonanStatusDTO, QueryPermohonanListDTO } from "@/lib/contract-types";
import { readPageSearch } from "@/lib/list-search";

export const HR_LIST_TAKE = 25;
/** The API refuses a period longer than 366 days (`GET /requests`). */
const PERIOD_MAX_DAYS = 366;
const DAY_MS = 86_400_000;
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const DATE = /^\d{4}-\d{2}-\d{2}$/;
const STATUSES: readonly PermohonanStatusDTO[] = ["PENDING", "APPROVED", "REJECTED", "CANCELLED", "EXPIRED"];
const KINDS: readonly PermohonanKindDTO[] = ["TIME_OFF", "DAY_CHANGE", "ATTENDANCE", "CANCELLATION"];

export interface HrListSearch {
    page: number;
    /** The page size of the URL. No `take` means `HR_LIST_TAKE`. */
    take?: number;
    status?: PermohonanStatusDTO;
    kind?: PermohonanKindDTO;
    employee_id?: string;
    from?: string;
    to?: string;
}

/** The time of a calendar date at 00:00 UTC, or null when the text is not a real date. */
function dateTime(value: unknown): number | null {
    if (typeof value !== "string" || !DATE.test(value)) return null;
    const time = Date.parse(`${value}T00:00:00Z`);
    return Number.isNaN(time) || new Date(time).toISOString().slice(0, 10) !== value ? null : time;
}

/** `/permohonan`. A period with both ends must be in order and at most 366 days; otherwise both ends drop. */
export const validateHrListSearch = (search: Record<string, unknown>): HrListSearch => {
    const out: HrListSearch = readPageSearch(search);
    const status = STATUSES.find((value) => value === search.status);
    const kind = KINDS.find((value) => value === search.kind);
    if (status) out.status = status;
    if (kind) out.kind = kind;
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

export const toHrListQuery = (search: HrListSearch): QueryPermohonanListDTO => ({
    page: search.page,
    take: search.take ?? HR_LIST_TAKE,
    ...(search.status ? { status: search.status } : {}),
    ...(search.kind ? { kind: search.kind } : {}),
    ...(search.employee_id ? { employee_id: search.employee_id } : {}),
    ...(search.from ? { from: search.from } : {}),
    ...(search.to ? { to: search.to } : {}),
});

/** The filters of the dialog. The period counts once. */
export const countHrFilters = (search: HrListSearch): number =>
    [search.status, search.kind, search.employee_id, search.from ?? search.to].filter(Boolean).length;
