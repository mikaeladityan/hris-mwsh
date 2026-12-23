import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { RosterList } from "@/features/schedule/components/roster-list";
import { validateRosterListSearch } from "@/features/schedule/roster-list.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/rosters/")({
    validateSearch: validateRosterListSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.read),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/schedule/rosters/" });
    return <RosterList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}
