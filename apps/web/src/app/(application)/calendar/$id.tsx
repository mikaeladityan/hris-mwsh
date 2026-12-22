import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { QueryCalendarDetailSchema } from "@/features/calendar/calendar-detail-search";
import { CalendarDetail } from "@/features/calendar/components/calendar-detail";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

// The active tab, the year of the day table, and the cancelled switch live in the URL (FD04).
export const Route = createFileRoute("/(application)/calendar/$id")({
    validateSearch: (search) => parseListSearch(QueryCalendarDetailSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.calendar.read),
    component: CalendarDetailRoute,
});

function CalendarDetailRoute() {
    const { id } = Route.useParams();
    const { tab, year, include_cancelled } = Route.useSearch();
    const navigate = Route.useNavigate();
    return (
        <CalendarDetail
            id={id}
            tab={tab ?? "hari"}
            year={year ?? new Date().getFullYear()}
            includeCancelled={include_cancelled ?? false}
            onTabChange={(next) => void navigate({ search: (prev) => ({ ...prev, tab: next }) })}
            onYearChange={(next) => void navigate({ search: (prev) => ({ ...prev, year: next }) })}
            onIncludeCancelledChange={(next) => void navigate({ search: (prev) => ({ ...prev, include_cancelled: next }) })}
        />
    );
}
