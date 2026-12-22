import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PatternList } from "@/features/schedule/components/pattern-list";
import { QuerySchedulePatternSchema } from "@hris/shared/schedule/pattern-query.schema";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/patterns/")({
    validateSearch: (search) => parseListSearch(QuerySchedulePatternSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.read),
    component: PatternList,
});
