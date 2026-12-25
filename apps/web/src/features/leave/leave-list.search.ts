// URL state of the backoffice leave lists (leave ui.md → URL state). The lists are paged with take 25 (user decision
// 2026-12-24, Q1). A value that does not fit is dropped: the route never throws on a bad URL (FD04).
import type {
    QueryLeaveAdjustmentImportListDTO,
    QueryLeaveBalanceLedgerDTO,
    QueryLeaveBalanceListDTO,
    QueryLeaveTypeListDTO,
} from "@/lib/contract-types";

export const LEAVE_ADMIN_TAKE = 25;

/** The employee status filter of the balance list (the contract query enum). */
type EmployeeStatusDTO = NonNullable<QueryLeaveBalanceListDTO["status"]>;

const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const SEARCH_MAX = 100;
/** The contract needs at least two characters for `search`. */
const SEARCH_MIN = 2;
const EMPLOYEE_STATUSES: readonly EmployeeStatusDTO[] = ["DRAFT", "PRE_ONBOARDING", "ACTIVE", "SUSPENDED", "OFFBOARDING", "INACTIVE", "CANCELLED"];

export interface PagedSearch {
    page: number;
}

export interface BalanceListSearch extends PagedSearch {
    search?: string;
    company_id?: string;
    division_id?: string;
    status?: EmployeeStatusDTO;
}

// Only a number or a text is read: `Number` on a parsed JSON object can throw, and the route never throws on a bad URL (FD04).
const readPage = (value: unknown): number => {
    if (typeof value !== "number" && typeof value !== "string") return 1;
    const page = Number(value);
    return Number.isInteger(page) && page >= 1 ? page : 1;
};

/** `/cuti/penyesuaian` and the ledger of `/cuti/saldo/$employeeId`: the page only. */
export const validatePagedSearch = (search: Record<string, unknown>): PagedSearch => ({ page: readPage(search.page) });

/** `/cuti/saldo`. */
export const validateBalanceListSearch = (search: Record<string, unknown>): BalanceListSearch => {
    const text = typeof search.search === "string" ? search.search.trim().slice(0, SEARCH_MAX) : "";
    const status = EMPLOYEE_STATUSES.find((value) => value === search.status);
    return {
        page: readPage(search.page),
        ...(text !== "" ? { search: text } : {}),
        ...(typeof search.company_id === "string" && GUID.test(search.company_id) ? { company_id: search.company_id } : {}),
        ...(typeof search.division_id === "string" && GUID.test(search.division_id) ? { division_id: search.division_id } : {}),
        ...(status ? { status } : {}),
    };
};

export const toBalanceListQuery = (search: BalanceListSearch): QueryLeaveBalanceListDTO => ({
    page: search.page,
    take: LEAVE_ADMIN_TAKE,
    ...(search.search && search.search.length >= SEARCH_MIN ? { search: search.search } : {}),
    ...(search.company_id ? { company_id: search.company_id } : {}),
    ...(search.division_id ? { division_id: search.division_id } : {}),
    ...(search.status ? { status: search.status } : {}),
});

export const toLedgerQuery = (search: PagedSearch): QueryLeaveBalanceLedgerDTO => ({ page: search.page, take: LEAVE_ADMIN_TAKE });

export interface TypeListSearch extends PagedSearch {
    active?: boolean;
}

/** `/data-master/jenis-cuti`: the page and the `active` filter. */
export const validateTypeListSearch = (search: Record<string, unknown>): TypeListSearch => {
    const active = search.active === true || search.active === "true" ? true : search.active === false || search.active === "false" ? false : undefined;
    return { page: readPage(search.page), ...(active === undefined ? {} : { active }) };
};

export const toTypeListQuery = (search: TypeListSearch): QueryLeaveTypeListDTO => ({
    page: search.page,
    take: LEAVE_ADMIN_TAKE,
    ...(search.active === undefined ? {} : { active: search.active }),
});

export const toRunListQuery = (search: PagedSearch): QueryLeaveAdjustmentImportListDTO => ({ page: search.page, take: LEAVE_ADMIN_TAKE });
