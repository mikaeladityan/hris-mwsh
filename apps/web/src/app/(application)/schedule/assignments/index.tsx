import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { AssignmentList } from "@/features/schedule/components/assignment-list";
import { QueryScheduleAssignmentSchema } from "@hris/shared/schedule/assignment-query.schema";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/assignments/")({
    validateSearch: (search) => parseListSearch(QueryScheduleAssignmentSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.read),
    component: AssignmentList,
});
