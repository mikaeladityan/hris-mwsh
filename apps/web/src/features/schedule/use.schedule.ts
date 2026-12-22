import { useCallback, useMemo } from "react";
import { skipToken, useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import type {
    QueryMeScheduleDTO,
    QueryScheduleAssignmentListDTO,
    QueryScheduleEmployeeLookupDTO,
    QuerySchedulePatternListDTO,
    QueryScheduleCycleListDTO,
    QueryScheduleRosterBoardDTO,
    QueryScheduleRosterCandidateDTO,
    QueryScheduleRosterDetailDTO,
    QueryScheduleRosterListDTO,
} from "@/lib/contract-types";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import { scheduleQueries, SCHEDULE_LIST_TAKE } from "./schedule.queries";
import { toScheduleAssignmentQuery, type QueryScheduleAssignmentDTO } from "@hris/shared/schedule/assignment-query.schema";
import { toSchedulePatternQuery, type QuerySchedulePatternDTO } from "@hris/shared/schedule/pattern-query.schema";

// `useSearch` resolves `from` against the route ID (group included); `useNavigate` against the fullPath (group stripped).
const PATTERN_ROUTE_ID = "/(application)/schedule/patterns/";
const PATTERN_ROUTE_PATH = "/schedule/patterns/";
const ASSIGNMENT_ROUTE_ID = "/(application)/schedule/assignments/";
const ASSIGNMENT_ROUTE_PATH = "/schedule/assignments/";

// Every read waits for its permission key (L073). The API `RequirePerm` stays the authority.
// "Jadwal Saya" is self-service: it has no permission key and waits only for the signed-in account (S01 exception).

/** The work pattern list page. Never fetches without `schedule:read`. */
export function useSchedulePatterns(params: QuerySchedulePatternListDTO) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.patterns(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/** One work pattern with its versions. Never fetches without an id or without `schedule:read`. */
export function useSchedulePattern(id: string | undefined) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.pattern(user?.id ?? "", id ?? "");
    return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/** The pattern assignment list page. Never fetches without `schedule:read`. */
export function useScheduleAssignments(params: QueryScheduleAssignmentListDTO) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.assignments(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/** The Siklus of a location (the filter, the list). Never fetches without `schedule:read`. */
export function useScheduleCycles(params: QueryScheduleCycleListDTO, enabled = true) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.cycles(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: enabled && user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/** One Siklus with its members and cells. Never fetches without an id or without `schedule:read`. */
export function useScheduleCycle(id: string | undefined) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.cycle(user?.id ?? "", id ?? "");
    return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/**
 * The own primary placement location and the earliest valid date (BR55): the lookup without a company, so it answers the data of the
 * own placement. Waits only for the account (a lookup has no key).
 */
export function useScheduleOwnLocation(enabled = true) {
    const user = useAtomValue(currentUserAtom);
    const options = scheduleQueries.startDate(user?.id ?? "", {});
    return useQuery({ ...options, queryFn: enabled && user ? options.queryFn : skipToken });
}

/** The Settings defaults of "Atur Jam Kerja" (AC125). Never fetches without `schedule:manage`. */
export function useSchedulePatternDefaults() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.patternDefaults(user?.id ?? "");
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.schedule.manage) ? options.queryFn : skipToken });
}

/** The earliest start date of a company (AC125). It is a lookup without a key, so it waits only for the account and a company id. */
export function useScheduleStartDate(companyId: string | undefined) {
    const user = useAtomValue(currentUserAtom);
    const options = scheduleQueries.startDate(user?.id ?? "", { company_id: companyId ?? "" });
    return useQuery({ ...options, queryFn: companyId && user ? options.queryFn : skipToken });
}

/** The employee picker of an assignment. Never fetches without `schedule:manage`. */
export function useScheduleEmployeeLookup(params: QueryScheduleEmployeeLookupDTO, enabled = true) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.employeeLookup(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: enabled && user && has(PERMISSIONS.schedule.manage) ? options.queryFn : skipToken });
}

/** The roster list page. Never fetches without `schedule:read`. */
export function useScheduleRosters(params: QueryScheduleRosterListDTO) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.rosters(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/** The board of a location and a period start (BR54). Never fetches without both values or without `schedule:read`. */
export function useScheduleBoard(params: Partial<QueryScheduleRosterBoardDTO>) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const ready = params.location_id !== undefined && params.period_start !== undefined;
    const options = scheduleQueries.board(user?.id ?? "", { location_id: params.location_id ?? "", period_start: params.period_start ?? "" });
    return useQuery({ ...options, queryFn: ready && user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/** One roster board. Never fetches without an id or without `schedule:read`. */
export function useScheduleRoster(id: string | undefined, params: QueryScheduleRosterDetailDTO = {}) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.roster(user?.id ?? "", id ?? "", params);
    return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.schedule.read) ? options.queryFn : skipToken });
}

/** The employees that a roster can still add. Never fetches without an id or without `schedule:rosterManage`. */
export function useScheduleRosterCandidates(id: string | undefined, params: QueryScheduleRosterCandidateDTO = {}) {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const options = scheduleQueries.rosterCandidates(user?.id ?? "", id ?? "", params);
    return useQuery({ ...options, queryFn: id && user && has(PERMISSIONS.schedule.rosterManage) ? options.queryFn : skipToken });
}

/** "Jadwal Saya": the own 14-day list. Self-service; it waits only for the signed-in account. */
export function useMySchedule(params: QueryMeScheduleDTO = {}) {
    const user = useAtomValue(currentUserAtom);
    const options = scheduleQueries.mine(user?.id ?? "", params);
    return useQuery({ ...options, queryFn: user ? options.queryFn : skipToken });
}

/** The pattern list page with derived totals for the list component. */
export function useSchedulePatternQuery(params: QuerySchedulePatternDTO) {
    const q = useSchedulePatterns(toSchedulePatternQuery(params));
    return {
        items: q.data?.items ?? [],
        total: q.data?.total ?? 0,
        isLoading: q.isLoading,
        isFetching: q.isFetching,
        isError: q.isError,
        refetch: q.refetch,
    };
}

// ── TableState — URL state via TanStack Router (FD04) ─────────────────────────
export function useSchedulePatternTableState() {
    const navigate = useNavigate({ from: PATTERN_ROUTE_PATH });
    const search = useSearch({ from: PATTERN_ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QuerySchedulePatternDTO>) =>
            navigate({
                from: PATTERN_ROUTE_PATH,
                search: (prev: QuerySchedulePatternDTO) => ({ ...prev, ...next }),
            }),
        [navigate],
    );

    const commitSearch = useCallback(
        (value: string) => {
            void patch({ search: value || undefined, page: 1 });
        },
        [patch],
    );
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);

    const queryParams = useMemo<QuerySchedulePatternDTO>(
        () => ({
            take: search.take ?? SCHEDULE_LIST_TAKE,
            page: search.page ?? 1,
            search: search.search,
            pattern_type: search.pattern_type,
            company_id: search.company_id,
            active: search.active,
            sortBy: search.sortBy,
            sortOrder: search.sortOrder,
        }),
        [search],
    );

    return {
        search: searchInput,
        setSearch: setSearchInput,
        queryParams,
        page: queryParams.page ?? 1,
        take: queryParams.take ?? SCHEDULE_LIST_TAKE,
        setPage: (page: number) => patch({ page }),
        setType: (pattern_type?: QuerySchedulePatternDTO["pattern_type"]) => patch({ pattern_type, page: 1 }),
        setCompany: (company_id?: string) => patch({ company_id, page: 1 }),
        setActive: (active?: boolean) => patch({ active, page: 1 }),
        setSort: (sortBy?: QuerySchedulePatternDTO["sortBy"], sortOrder?: QuerySchedulePatternDTO["sortOrder"]) => patch({ sortBy, sortOrder, page: 1 }),
    };
}

/** The assignment list page with derived totals for the list component. */
export function useScheduleAssignmentQuery(params: QueryScheduleAssignmentDTO) {
    const q = useScheduleAssignments(toScheduleAssignmentQuery(params));
    return {
        items: q.data?.items ?? [],
        total: q.data?.total ?? 0,
        isLoading: q.isLoading,
        isFetching: q.isFetching,
        isError: q.isError,
        refetch: q.refetch,
    };
}

// ── TableState of the assignments — URL state via TanStack Router (FD04) ─────
export function useScheduleAssignmentTableState() {
    const navigate = useNavigate({ from: ASSIGNMENT_ROUTE_PATH });
    const search = useSearch({ from: ASSIGNMENT_ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryScheduleAssignmentDTO>) =>
            navigate({
                from: ASSIGNMENT_ROUTE_PATH,
                search: (prev: QueryScheduleAssignmentDTO) => ({ ...prev, ...next }),
            }),
        [navigate],
    );

    const commitSearch = useCallback(
        (value: string) => {
            void patch({ search: value || undefined, page: 1 });
        },
        [patch],
    );
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);

    const queryParams = useMemo<QueryScheduleAssignmentDTO>(
        () => ({
            take: search.take ?? SCHEDULE_LIST_TAKE,
            page: search.page ?? 1,
            search: search.search,
            pattern_id: search.pattern_id,
            target_level: search.target_level,
            status: search.status,
        }),
        [search],
    );

    return {
        search: searchInput,
        setSearch: setSearchInput,
        queryParams,
        page: queryParams.page ?? 1,
        take: queryParams.take ?? SCHEDULE_LIST_TAKE,
        setPage: (page: number) => patch({ page }),
        setPattern: (pattern_id?: string) => patch({ pattern_id, page: 1 }),
        setLevel: (target_level?: QueryScheduleAssignmentDTO["target_level"]) => patch({ target_level, page: 1 }),
        setStatus: (status?: QueryScheduleAssignmentDTO["status"]) => patch({ status, page: 1 }),
    };
}
