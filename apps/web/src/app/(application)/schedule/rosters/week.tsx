import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { RosterBoard } from "@/features/schedule/components/roster-board";
import { validateRosterBoardSearch } from "@/features/schedule/roster-board.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/rosters/week")({
    validateSearch: validateRosterBoardSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.read),
    component: WeekPage,
});

function WeekPage() {
    const { location_id, period_start, division_id, cycle_id, q } = Route.useSearch();
    const navigate = useNavigate({ from: "/schedule/rosters/week" });
    return (
        <RosterBoard
            locationId={location_id}
            periodStart={period_start}
            filters={{ division_id, cycle_id, q }}
            // A filter replaces the URL entry, so Back leaves the grid instead of undoing each letter.
            onFilters={(next) => void navigate({ search: { location_id, period_start, ...next }, replace: true })}
            onMove={(next) => void navigate({ search: { location_id, period_start: next, division_id, cycle_id, q } })}
        />
    );
}
