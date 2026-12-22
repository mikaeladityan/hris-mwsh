import { createFileRoute } from "@tanstack/react-router";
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
    const { location_id, period_start } = Route.useSearch();
    return <RosterBoard locationId={location_id} periodStart={period_start} />;
}
