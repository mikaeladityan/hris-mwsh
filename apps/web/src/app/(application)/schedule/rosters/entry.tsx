import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { RosterEntry } from "@/features/schedule/components/roster-entry";
import { validateRosterListSearch } from "@/features/schedule/roster-list.search";
import { PERMISSIONS } from "@/shared/permissions";

/** The target of the menu item "Jadwal Mingguan" (BR55): it redirects to the grid of the own location or to the list. */
export const Route = createFileRoute("/(application)/schedule/rosters/entry")({
    validateSearch: validateRosterListSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.read),
    component: EntryPage,
});

function EntryPage() {
    return <RosterEntry search={Route.useSearch()} />;
}
