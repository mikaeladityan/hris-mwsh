import { createFileRoute, Link } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { requirePermission } from "@/features/auth/require-permission";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeImportRowSchema } from "@hris/shared/employee/employee-import-query.schema";

// Shell of the batch page. T29 swaps the body for the object page; the guard and the search stay (FA01).
// Either import key opens it: the API answers 404 for a batch outside the company scope.
export const Route = createFileRoute("/(application)/employee/import/batches/$id")({
    validateSearch: (search) => parseListSearch(QueryEmployeeImportRowSchema, search),
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.employee.import, PERMISSIONS.employee.importApprove]),
    component: ImportBatchDetailRoute,
});

function ImportBatchDetailRoute() {
    usePageTitle("Batch Impor");
    return (
        <div className="flex flex-col gap-4">
            <h1 className="text-xl font-semibold">Batch Impor</h1>
            <Button asChild variant="outline" className="w-fit">
                <Link to="/employee/import/batches">Riwayat Impor</Link>
            </Button>
        </div>
    );
}
