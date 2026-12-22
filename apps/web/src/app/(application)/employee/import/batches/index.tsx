import { createFileRoute, Link } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { requirePermission } from "@/features/auth/require-permission";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeImportBatchSchema } from "@hris/shared/employee/employee-import-query.schema";

// Shell of the batch list. T28 swaps the body for the list; the guard and the search stay (FA01).
// Either import key opens the list: the uploader and the approver both read the batches in their company scope.
export const Route = createFileRoute("/(application)/employee/import/batches/")({
    validateSearch: (search) => parseListSearch(QueryEmployeeImportBatchSchema, search),
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.employee.import, PERMISSIONS.employee.importApprove]),
    component: ImportBatchListRoute,
});

function ImportBatchListRoute() {
    usePageTitle("Riwayat Impor");
    return (
        <div className="flex flex-col gap-4">
            <h1 className="text-xl font-semibold">Riwayat Impor</h1>
            <Button asChild variant="outline" className="w-fit">
                <Link to="/employee/import">Impor Karyawan</Link>
            </Button>
        </div>
    );
}
