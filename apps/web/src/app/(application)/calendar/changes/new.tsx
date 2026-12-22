import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { QueryCalendarChangeNewSchema } from "@/features/calendar/calendar-change-form";
import { ChangeForm } from "@/features/calendar/components/change-form";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

// The calendar and the day that the day table preselects come from the URL (FD04). Only a maker opens the form.
export const Route = createFileRoute("/(application)/calendar/changes/new")({
    validateSearch: (search) => parseListSearch(QueryCalendarChangeNewSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.calendar.manage),
    component: ChangeNewRoute,
});

function ChangeNewRoute() {
    const { calendar_id, entry_id } = Route.useSearch();
    return <ChangeForm calendarId={calendar_id} entryId={entry_id} />;
}
