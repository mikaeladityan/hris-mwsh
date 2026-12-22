import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { ExpiringList } from "@/features/organization/components/expiring-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryExpiringContractSchema } from "@hris/shared/organization/expiring-query.schema";

export const Route = createFileRoute("/(application)/organization/contracts/expiring")({
    validateSearch: (search) => parseListSearch(QueryExpiringContractSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.read),
    component: ExpiringList,
});
