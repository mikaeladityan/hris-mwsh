import type { QueryScheduleRosterListDTO, ScheduleRosterStatusDTO } from "@/lib/contract-types";

const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const DATE = /^\d{4}-\d{2}-\d{2}$/;
const STATUSES = ["DRAFT", "SUBMITTED", "APPROVED", "LOCKED"] as const;

/** `ALL` is the choice "Semua": it turns the default by key off (BR55). No value means "the default by key". */
export type RosterListStatus = ScheduleRosterStatusDTO | "ALL";

export interface RosterListSearch {
    page: number;
    status?: RosterListStatus;
    location_id?: string;
    period_from?: string;
    period_to?: string;
}

/** The URL state of `/schedule/rosters` (ui.md → List state in the URL). A value that does not fit is dropped. */
export const validateRosterListSearch = (search: Record<string, unknown>): RosterListSearch => {
    const page = Number(search.page);
    const status = typeof search.status === "string" && ([...STATUSES, "ALL"] as string[]).includes(search.status) ? (search.status as RosterListStatus) : undefined;
    return {
        page: Number.isInteger(page) && page >= 1 ? page : 1,
        ...(status ? { status } : {}),
        ...(typeof search.location_id === "string" && GUID.test(search.location_id) ? { location_id: search.location_id } : {}),
        ...(typeof search.period_from === "string" && DATE.test(search.period_from) ? { period_from: search.period_from } : {}),
        ...(typeof search.period_to === "string" && DATE.test(search.period_to) ? { period_to: search.period_to } : {}),
    };
};

/** What the account opens on (BR55): an approver sees the rows that wait for approval, the lock key sees the rows that are ready to lock. */
export function defaultRosterStatus(can: { approve: boolean; lock: boolean }): ScheduleRosterStatusDTO | undefined {
    if (can.approve) return "SUBMITTED";
    if (can.lock) return "APPROVED";
    return undefined;
}

/** The API query of a list search. Without a status in the URL the default by key applies; `ALL` sends none. */
export function toRosterListQuery(search: RosterListSearch, take: number, fallbackStatus: ScheduleRosterStatusDTO | undefined): QueryScheduleRosterListDTO {
    const status = search.status === undefined ? fallbackStatus : search.status === "ALL" ? undefined : search.status;
    return {
        page: search.page,
        take,
        ...(status ? { status } : {}),
        ...(search.location_id ? { location_id: search.location_id } : {}),
        ...(search.period_from ? { period_from: search.period_from } : {}),
        ...(search.period_to ? { period_to: search.period_to } : {}),
    };
}
