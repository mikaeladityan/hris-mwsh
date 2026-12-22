import { queryOptions } from "@tanstack/react-query";
import type {
    QueryMeScheduleDTO,
    QueryScheduleAssignmentListDTO,
    QueryScheduleEmployeeLookupDTO,
    QueryScheduleStartDateDTO,
    QueryScheduleCycleListDTO,
    QueryScheduleRosterBoardDTO,
    QuerySchedulePatternListDTO,
    QueryScheduleRosterCandidateDTO,
    QueryScheduleRosterDetailDTO,
    QueryScheduleRosterListDTO,
} from "@/lib/contract-types";
import * as scheduleService from "./schedule.service";

export const SCHEDULE_KEY = ["schedule"] as const;

/** Page size of the schedule lists (`schedule/ui.md` → List mode): patterns, assignments, and rosters. */
export const SCHEDULE_LIST_TAKE = 25;

/** `staleTime` of the paged lists (`schedule/ui.md` → List mode). */
export const SCHEDULE_LIST_STALE_TIME = 30_000;

/** `staleTime` of the 14-day "Jadwal Saya" list (`schedule/ui.md` → List mode). */
export const SCHEDULE_MINE_STALE_TIME = 60_000;

// Schedule rows are company-scoped and hold planned work of named employees. Each key carries the signed-in account id,
// so a later session in the same tab never reads rows that an earlier account loaded (FS02). The root still invalidates all.
// The roster grid has no cache beyond the open page: `staleTime: 0` makes each open fetch the newest `row_version`.
export const scheduleQueries = {
    patterns: (accountScope: string, params: QuerySchedulePatternListDTO) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "patterns", params] as const,
            queryFn: () => scheduleService.listPatterns(params),
            staleTime: SCHEDULE_LIST_STALE_TIME,
        }),
    pattern: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "pattern", id] as const,
            queryFn: () => scheduleService.patternDetail(id),
            staleTime: SCHEDULE_LIST_STALE_TIME,
        }),
    assignments: (accountScope: string, params: QueryScheduleAssignmentListDTO) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "assignments", params] as const,
            queryFn: () => scheduleService.listAssignments(params),
            staleTime: SCHEDULE_LIST_STALE_TIME,
        }),
    employeeLookup: (accountScope: string, params: QueryScheduleEmployeeLookupDTO) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "employee-lookup", params] as const,
            queryFn: () => scheduleService.lookupEmployees(params),
            staleTime: SCHEDULE_LIST_STALE_TIME,
        }),
    cycles: (accountScope: string, params: QueryScheduleCycleListDTO) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "cycles", params] as const,
            queryFn: () => scheduleService.listCycles(params),
            staleTime: SCHEDULE_LIST_STALE_TIME,
        }),
    cycle: (accountScope: string, id: string) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "cycle", id] as const,
            queryFn: () => scheduleService.cycleDetail(id),
            staleTime: 0,
        }),
    patternDefaults: (accountScope: string) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "pattern-defaults"] as const,
            queryFn: () => scheduleService.lookupPatternDefaults(),
            staleTime: SCHEDULE_LIST_STALE_TIME,
        }),
    /** The total of one status for the sidebar badge (BR55, AC122): one row is enough, the answer carries `total`. Stale time 60 s. */
    rosterCount: (accountScope: string, status: "SUBMITTED" | "APPROVED") =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "roster-count", status] as const,
            queryFn: () => scheduleService.listRosters({ status, page: 1, take: 1 }),
            staleTime: 60_000,
        }),
    startDate: (accountScope: string, params: QueryScheduleStartDateDTO) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "start-date", params] as const,
            queryFn: () => scheduleService.lookupStartDate(params),
            staleTime: 0,
        }),
    rosters: (accountScope: string, params: QueryScheduleRosterListDTO) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "rosters", params] as const,
            queryFn: () => scheduleService.listRosters(params),
            staleTime: SCHEDULE_LIST_STALE_TIME,
        }),
    board: (accountScope: string, params: QueryScheduleRosterBoardDTO) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "board", params] as const,
            queryFn: () => scheduleService.rosterBoard(params),
            staleTime: 0,
        }),
    roster: (accountScope: string, id: string, params: QueryScheduleRosterDetailDTO = {}) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "roster", id, params] as const,
            queryFn: () => scheduleService.rosterDetail(id, params),
            staleTime: 0,
        }),
    rosterCandidates: (accountScope: string, id: string, params: QueryScheduleRosterCandidateDTO = {}) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "roster-candidates", id, params] as const,
            queryFn: () => scheduleService.rosterCandidates(id, params),
            staleTime: 0,
        }),
    mine: (accountScope: string, params: QueryMeScheduleDTO = {}) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "mine", params] as const,
            queryFn: () => scheduleService.mySchedule(params),
            staleTime: SCHEDULE_MINE_STALE_TIME,
        }),
};
