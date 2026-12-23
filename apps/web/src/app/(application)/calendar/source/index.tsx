import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { QueryCalendarSourceSchema } from "@/features/calendar/calendar-source-search";
import { SourcePage } from "@/features/calendar/components/source-page";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

// The active tab and the year of "Data Sumber" live in the URL (FD04).
export const Route = createFileRoute("/(application)/calendar/source/")({
    validateSearch: (search) => parseListSearch(QueryCalendarSourceSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.calendar.read),
    component: SourcePage,
});
