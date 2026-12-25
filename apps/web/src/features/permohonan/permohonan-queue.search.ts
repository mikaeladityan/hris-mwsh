// URL state, wire query, tab counts, and pager of the approval queue (permohonan ui.md → Queue, List state in the URL, BR20).
// A value that does not fit is dropped: the route never throws on a bad URL (FD04).
import type {
    PermohonanInboxTabDTO,
    PermohonanKindDTO,
    PermohonanStatusDTO,
    QueryPermohonanInboxListDTO,
    ResponsePermohonanInboxDTO,
} from "@/lib/contract-types";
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
    /** The position after the merge window. It replaces `page` (BR20). */
    cursor?: string;
}

/** `/permohonan/persetujuan`. The filters belong to the tab `team`; the tab `waiting` has no filter row (DS-F02). */
export const validateQueueSearch = (search: Record<string, unknown>): QueueSearch => {
    const tab: PermohonanInboxTabDTO = search.tab === "team" ? "team" : "waiting";
    const cursor = typeof search.cursor === "string" && search.cursor.length >= 1 && search.cursor.length <= CURSOR_MAX ? search.cursor : undefined;
    const page = Number(search.page);
    const base: QueueSearch = { tab, page: !cursor && Number.isInteger(page) && page >= 1 ? page : 1 };
    if (cursor) base.cursor = cursor;
    if (tab === "team") {
        const status = STATUSES.find((value) => value === search.status);
        const kind = KINDS.find((value) => value === search.kind);
        if (status) base.status = status;
        if (kind) base.kind = kind;
        if (typeof search.employee_id === "string" && GUID.test(search.employee_id)) base.employee_id = search.employee_id;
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
    };
}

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
