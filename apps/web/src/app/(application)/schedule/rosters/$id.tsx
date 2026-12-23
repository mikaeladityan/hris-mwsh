import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { RosterById } from "@/features/schedule/components/roster-by-id";
import { validateRosterBoardSearch } from "@/features/schedule/roster-board.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/rosters/$id")({
    validateSearch: validateRosterBoardSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.read),
    component: RosterPage,
});

function RosterPage() {
    const { id } = Route.useParams();
    const { division_id, cycle_id, q } = Route.useSearch();
    const navigate = useNavigate();
    return (
        <RosterById
            id={id}
            filters={{ division_id, cycle_id, q }}
            onFilters={(next) => void navigate({ to: "/schedule/rosters/$id", params: { id }, search: next, replace: true })}
            onMove={(locationId, periodStart) => void navigate({ to: "/schedule/rosters/week", search: { location_id: locationId, period_start: periodStart } })}
        />
    );
}
