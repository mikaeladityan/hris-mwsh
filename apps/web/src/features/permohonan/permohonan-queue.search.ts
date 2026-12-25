// URL state, wire query, tab counts, and pager of the approval queue (permohonan ui.md → Queue, List state in the URL, BR20).
// A value that does not fit is dropped: the route never throws on a bad URL (FD04).
import type {
    PermohonanInboxTabDTO,
    PermohonanKindDTO,
    PermohonanStatusDTO,
    QueryPermohonanInboxListDTO,
    ResponsePermohonanInboxDTO,
} from "@/lib/contract-types";
import { readPageSearch, readPeriodSearch } from "@/lib/list-search";
import { isInsideInboxWindow, PERMOHONAN_INBOX_WINDOW } from "./permohonan.queries";

export const QUEUE_TAKE = 25;
const CURSOR_MAX = 512;
const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const STATUSES: readonly PermohonanStatusDTO[] = ["PENDING", "APPROVED", "REJECTED", "CANCELLED", "EXPIRED"];
const KINDS: readonly PermohonanKindDTO[] = ["TIME_OFF", "DAY_CHANGE", "ATTENDANCE", "CANCELLATION"];

export interface QueueSearch {
    tab: PermohonanInboxTabDTO;
    page: number;
    /** Team tab filters. */
    status?: PermohonanStatusDTO;
    kind?: PermohonanKindDTO;
    employee_id?: string;
    from?: string;
    to?: string;
    /** The position after the merge window. It replaces `page` (BR20). */
    cursor?: string;
}

/** `/permohonan/persetujuan`. The filters belong to the tab `team`; the tab `waiting` has no filter row (DS-F02). */
export const validateQueueSearch = (search: Record<string, unknown>): QueueSearch => {
    const tab: PermohonanInboxTabDTO = search.tab === "team" ? "team" : "waiting";
    const cursor = typeof search.cursor === "string" && search.cursor.length >= 1 && search.cursor.length <= CURSOR_MAX ? search.cursor : undefined;
    // The queue has a fixed take (`QUEUE_TAKE`): only the page of the URL counts. A cursor replaces the page (BR20).
    const base: QueueSearch = { tab, page: cursor ? 1 : readPageSearch(search).page };
    if (cursor) base.cursor = cursor;
    if (tab === "team") {
        const status = STATUSES.find((value) => value === search.status);
        const kind = KINDS.find((value) => value === search.kind);
        if (status) base.status = status;
        if (kind) base.kind = kind;
        if (typeof search.employee_id === "string" && GUID.test(search.employee_id)) base.employee_id = search.employee_id;
        Object.assign(base, readPeriodSearch(search));
    }
    return base;
};

/** The wire query. A cursor search sends no page (`cursor` and `page` together give 422). */
export function toInboxQuery(search: QueueSearch): QueryPermohonanInboxListDTO {
    return {
        tab: search.tab,
        take: QUEUE_TAKE,
        ...(search.cursor ? { cursor: search.cursor } : { page: search.page }),
        ...(search.status ? { status: search.status } : {}),
        ...(search.kind ? { kind: search.kind } : {}),
        ...(search.employee_id ? { employee_id: search.employee_id } : {}),
        ...(search.from ? { from: search.from } : {}),
        ...(search.to ? { to: search.to } : {}),
    };
}

/** The filters of the tab `team` that are set. The period counts once. */
export const countQueueFilters = (search: QueueSearch): number => [search.status, search.kind, search.employee_id, search.from ?? search.to].filter(Boolean).length;

/** `Tim Saya` shows only for a holder of `permohonan:approve`; the server enforces it (AC37, to3-s2-F4). */
export function visibleQueueTabs(canTeam: boolean): ReadonlyArray<{ value: PermohonanInboxTabDTO; label: string }> {
    return canTeam
        ? [
              { value: "waiting", label: "Menunggu Saya" },
              { value: "team", label: "Tim Saya" },
          ]
        : [{ value: "waiting", label: "Menunggu Saya" }];
}

/** Both counts come from one response. A null count shows no number: partial answer, or no team key (BR20, AC36). */
export function queueCounts(response: ResponsePermohonanInboxDTO | undefined): { waiting: number | null; team: number | null } {
    return { waiting: response?.waiting_count ?? null, team: response?.team_count ?? null };
}

export interface QueuePager {
    /** The total for the page numbers: capped at the merge window, 0 when the answer is partial. */
    total: number;
    /** `Berikutnya` sends the `next_cursor` of the response. */
    showNext: boolean;
    onCursor: boolean;
}

/** Page numbers inside the window; after its last page, and on a cursor page, `Berikutnya` while the response holds a cursor. */
export function queuePager(response: ResponsePermohonanInboxDTO, search: QueueSearch): QueuePager {
    const onCursor = Boolean(search.cursor);
    const atWindowEnd = !isInsideInboxWindow(search.page + 1, QUEUE_TAKE);
    return {
        total: Math.min(response.total ?? 0, PERMOHONAN_INBOX_WINDOW),
        showNext: response.next_cursor !== null && (onCursor || atWindowEnd),
        onCursor,
    };
}
