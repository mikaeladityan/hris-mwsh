import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { ChangeWorklist } from "@/features/calendar/components/change-worklist";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryCalendarChangeSchema } from "@hris/shared/calendar/change.schema";

// The tab `scope` and the page live in the URL (FD04); the first tab depends on the permissions of the account.
export const Route = createFileRoute("/(application)/calendar/changes/")({
    validateSearch: (search) => parseListSearch(QueryCalendarChangeSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.calendar.read),
    component: ChangeWorklist,
});
