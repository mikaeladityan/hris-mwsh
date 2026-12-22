import { createFileRoute, Link } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeImportWizardSchema } from "@hris/shared/employee/employee-import-query.schema";
import { parseListSearch } from "@/lib/list-search";

// Shell of the import wizard. T26 swaps the body for the wizard; the guard and the search stay (FA01).
export const Route = createFileRoute("/(application)/employee/import/")({
    validateSearch: (search) => parseListSearch(QueryEmployeeImportWizardSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.import),
    component: ImportWizardRoute,
});

function ImportWizardRoute() {
    usePageTitle("Impor Karyawan");
    return (
        <div className="flex flex-col gap-4">
            <h1 className="text-xl font-semibold">Impor Karyawan</h1>
            <Button asChild variant="outline" className="w-fit">
                <Link to="/employee/import/batches">Riwayat Impor</Link>
            </Button>
        </div>
    );
}
