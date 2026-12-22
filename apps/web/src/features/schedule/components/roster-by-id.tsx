import { Skeleton } from "@/components/ui/skeleton";
import { useScheduleRoster } from "../use.schedule";
import { RosterBoard } from "./roster-board";

/**
 * `/schedule/rosters/$id`: the grid of one roster. The detail gives the location and the period start; the board read of that
 * chain shows the current revision (ui.md: one component for both routes).
 */
export function RosterById({ id }: { id: string }) {
    const roster = useScheduleRoster(id);
    if (roster.isLoading) return <Skeleton className="h-64 w-full" />;
    return <RosterBoard locationId={roster.data?.location.id} periodStart={roster.data?.period_start} />;
}
