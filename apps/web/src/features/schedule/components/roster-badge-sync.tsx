import { useEffect } from "react";
import { skipToken, useQuery } from "@tanstack/react-query";
import { useAtomValue, useSetAtom } from "jotai";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import { rosterBadgeAtom, rosterBadgeOf } from "../roster-badge";
import { scheduleQueries } from "../schedule.queries";

/**
 * Keeps the count of the sidebar badge (BR55, AC122): the rows that wait for approval for the approve key, the rows ready to lock for
 * the lock key, the sum for both. It renders nothing and reads the list with one row, so only `total` matters. UX only.
 */
export function RosterBadgeSync() {
    const user = useAtomValue(currentUserAtom);
    const { has } = usePermissions();
    const setBadge = useSetAtom(rosterBadgeAtom);
    const scope = user?.id ?? "";
    const canRead = user !== null && has(PERMISSIONS.schedule.read);
    const approve = scheduleQueries.rosterCount(scope, "SUBMITTED");
    const lock = scheduleQueries.rosterCount(scope, "APPROVED");
    const wantApprove = canRead && has(PERMISSIONS.schedule.rosterApprove);
    const wantLock = canRead && has(PERMISSIONS.schedule.rosterLock);
    const approveTotal = useQuery({ ...approve, queryFn: wantApprove ? approve.queryFn : skipToken }).data?.total;
    const lockTotal = useQuery({ ...lock, queryFn: wantLock ? lock.queryFn : skipToken }).data?.total;

    useEffect(() => {
        setBadge(rosterBadgeOf({ approve: wantApprove ? (approveTotal ?? 0) : null, lock: wantLock ? (lockTotal ?? 0) : null }));
    }, [setBadge, wantApprove, wantLock, approveTotal, lockTotal]);
    return null;
}
