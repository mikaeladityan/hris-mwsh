import { queryOptions } from "@tanstack/react-query";
import type {
    QueryCalendarChangeListDTO,
    QueryCalendarEntryDTO,
    QueryCalendarListDTO,
    ResponseCalendarSourceRunListDTO,
} from "@/lib/contract-types";
import * as calendarService from "./calendar.service";

/** Root of every calendar query key; a mutation invalidates this root (FD05). */
export const CALENDAR_KEY = ["calendar"] as const;

// `ui.md` → List loading mode: every read of this module has staleTime 30 s.
const STALE_TIME = 30_000;

/** The run table polls every 3 s while a run is QUEUED or RUNNING (DS-M05). */
export const SOURCE_RUN_POLL_MS = 3_000;

/** `refetchInterval` of the run table: poll while the newest run has not ended, else stop. */
export const nextSourceRunPoll = (data: ResponseCalendarSourceRunListDTO | undefined): number | false => {
    const newest = data?.items[0];
    return newest !== undefined && (newest.status === "QUEUED" || newest.status === "RUNNING") ? SOURCE_RUN_POLL_MS : false;
};

export const calendarQueries = {
    list: (params: QueryCalendarListDTO) =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "list", params] as const, queryFn: () => calendarService.list(params), staleTime: STALE_TIME }),
    detail: (id: string) =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "detail", id] as const, queryFn: () => calendarService.detail(id), staleTime: STALE_TIME }),
    entries: (id: string, query: QueryCalendarEntryDTO) =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "entries", id, query] as const, queryFn: () => calendarService.entries(id, query), staleTime: STALE_TIME }),
    assignments: (id: string) =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "assignments", id] as const, queryFn: () => calendarService.assignments(id), staleTime: STALE_TIME }),
    changes: (params: QueryCalendarChangeListDTO) =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "changes", params] as const, queryFn: () => calendarService.changes(params), staleTime: STALE_TIME }),
    change: (id: string) =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "change", id] as const, queryFn: () => calendarService.changeDetail(id), staleTime: STALE_TIME }),
    sourceStatus: () =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "source", "status"] as const, queryFn: () => calendarService.sourceStatus(), staleTime: STALE_TIME }),
    sourceRuns: () =>
        queryOptions({
            queryKey: [...CALENDAR_KEY, "source", "runs"] as const,
            queryFn: () => calendarService.sourceRuns(),
            staleTime: STALE_TIME,
            refetchInterval: (query) => nextSourceRunPoll(query.state.data),
        }),
    sourceDays: (year: number) =>
        queryOptions({ queryKey: [...CALENDAR_KEY, "source", "days", year] as const, queryFn: () => calendarService.sourceDays(year), staleTime: STALE_TIME }),
};
