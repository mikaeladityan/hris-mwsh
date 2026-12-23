import { Navigate } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { Skeleton } from "@/components/ui/skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import { nextPeriodStart } from "../roster-entry.logic";
import type { RosterListSearch } from "../roster-list.search";
import { useScheduleOwnLocation } from "../use.schedule";

/**
 * The entry of the menu item "Jadwal Mingguan" (BR55, ui.md → Entry to Jadwal Mingguan). A holder of `schedule:roster:manage` with a primary
 * placement opens the grid of the next period of the own location. Every other case opens the list: no key, no placement (the location is
 * null), no known date, a failed lookup, or a link of the count badge (it keeps its status). UX only: the API decides what each read returns.
 */
export function RosterEntry({ search }: { search: RosterListSearch }) {
    usePageTitle("Jadwal Mingguan");
    const { has } = usePermissions();
    const canManage = has(PERMISSIONS.schedule.rosterManage);
    const own = useScheduleOwnLocation(canManage && search.status === undefined);

    const list = <Navigate to="/schedule/rosters" search={search} replace />;
    if (search.status !== undefined || !canManage) return list;
    if (own.isLoading) return <Skeleton className="h-24 w-full" />;
    const locationId = own.data?.own_location_id;
    const earliest = own.data?.earliest_valid_from;
    if (own.isError || !locationId || !earliest) return list;
    return <Navigate to="/schedule/rosters/week" search={{ location_id: locationId, period_start: nextPeriodStart(earliest) }} replace />;
}
