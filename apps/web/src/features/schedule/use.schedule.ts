import { skipToken, useQuery } from "@tanstack/react-query";
import { useAtomValue } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import type {
    QueryMeScheduleDTO,
    QueryScheduleAssignmentListDTO,
    QueryScheduleEmployeeLookupDTO,
    QuerySchedulePatternListDTO,
    QueryScheduleRosterCandidateDTO,
    QueryScheduleRosterDetailDTO,
    QueryScheduleRosterListDTO,
} from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { scheduleQueries } from "./schedule.queries";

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
