import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { ImportBatchList } from "@/features/employee/import/components/import-batch-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeImportBatchSchema, type QueryEmployeeImportBatchDTO } from "@hris/shared/employee/employee-import-query.schema";

// Either import key opens the list: the uploader and the approver both read the batches in their company scope.
export const Route = createFileRoute("/(application)/employee/import/batches/")({
    validateSearch: (search) => parseListSearch(QueryEmployeeImportBatchSchema, search),
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.employee.import, PERMISSIONS.employee.importApprove]),
    component: ImportBatchListRoute,
});

function ImportBatchListRoute() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: Route.fullPath });
    // Filters, page, and sort live in the URL (FD04).
    const patch = (next: Partial<QueryEmployeeImportBatchDTO>) =>
        navigate({ search: (prev: QueryEmployeeImportBatchDTO) => ({ ...prev, ...next }) });
    return <ImportBatchList search={search} onSearchChange={patch} />;
}
