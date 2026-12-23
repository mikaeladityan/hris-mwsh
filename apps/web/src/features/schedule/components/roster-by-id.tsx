import { Skeleton } from "@/components/ui/skeleton";
import type { RosterBoardFilters } from "../roster-board.search";
import { useScheduleRoster } from "../use.schedule";
import { RosterBoard } from "./roster-board";

interface Props {
    id: string;
    filters: RosterBoardFilters;
    onFilters: (next: RosterBoardFilters) => void;
    /** Another week is not a revision of this roster: the route opens the week route with this location. */
    onMove: (locationId: string, periodStart: string) => void;
}

/**
 * `/schedule/rosters/$id`: the grid of one roster. The detail gives the location and the period start; the board read of that
 * chain shows the current revision (ui.md: one component for both routes).
 */
export function RosterById({ id, filters, onFilters, onMove }: Props) {
    const roster = useScheduleRoster(id);
    if (roster.isLoading) return <Skeleton className="h-64 w-full" />;
    const locationId = roster.data?.location.id;
    return (
        <RosterBoard
            locationId={locationId}
            periodStart={roster.data?.period_start}
            filters={filters}
            onFilters={onFilters}
            onMove={(periodStart) => locationId && onMove(locationId, periodStart)}
        />
    );
}
