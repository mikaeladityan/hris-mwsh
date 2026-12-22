import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { EmployeeList } from "@/features/employee/components/employee-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeSchema } from "@hris/shared/employee/employee-query.schema";

export const Route = createFileRoute("/(application)/employees/")({
    validateSearch: (search) => parseListSearch(QueryEmployeeSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.read),
    component: EmployeeList,
});
