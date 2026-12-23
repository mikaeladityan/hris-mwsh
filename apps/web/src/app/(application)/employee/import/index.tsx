import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { usePageTitle } from "@/components/providers/page-title";
import { requirePermission } from "@/features/auth/require-permission";
import { ImportWizard } from "@/features/employee/import/components/import-wizard";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryEmployeeImportWizardSchema } from "@hris/shared/employee/employee-import-query.schema";
import { parseListSearch } from "@/lib/list-search";

export const Route = createFileRoute("/(application)/employee/import/")({
    validateSearch: (search) => parseListSearch(QueryEmployeeImportWizardSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.import),
    component: ImportWizardRoute,
});

function ImportWizardRoute() {
    usePageTitle("Impor Karyawan");
    const { batch } = Route.useSearch();
    const navigate = useNavigate({ from: Route.fullPath });
    return (
        <ImportWizard
            batchId={batch}
            // The batch id goes in the URL, so a reload resumes at the same batch.
            onUploaded={(id) => navigate({ search: { batch: id } })}
            onRestart={() => navigate({ search: {} })}
            // The submitted batch is read-only here: its page shows the state (SUBMITTED).
            onSubmitted={(id) => navigate({ to: "/employee/import/batches/$id", params: { id } })}
        />
    );
}
