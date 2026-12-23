import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { CalendarList } from "@/features/calendar/components/calendar-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryCalendarSchema } from "@hris/shared/calendar/calendar.schema";

export const Route = createFileRoute("/(application)/calendar/")({
    validateSearch: (search) => parseListSearch(QueryCalendarSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.calendar.read),
    component: CalendarList,
});
