import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { ImportBatchDetail } from "@/features/employee/import/components/import-batch-detail";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeImportRowSchema } from "@hris/shared/employee/employee-import-query.schema";

// Either import key opens it: the API answers 404 for a batch outside the company scope.
export const Route = createFileRoute("/(application)/employee/import/batches/$id")({
    validateSearch: (search) => parseListSearch(QueryEmployeeImportRowSchema, search),
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.employee.import, PERMISSIONS.employee.importApprove]),
    component: ImportBatchDetailRoute,
});

function ImportBatchDetailRoute() {
    const { id } = Route.useParams();
    return <ImportBatchDetail id={id} />;
}
