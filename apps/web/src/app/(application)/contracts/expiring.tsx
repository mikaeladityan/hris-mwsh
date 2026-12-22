import { Link, createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryExpiringContractSchema } from "@hris/shared/organization/expiring-query.schema";

// Route shell (T33). T44 replaces the component with the worklist of `organization/ui.md`.
export const Route = createFileRoute("/(application)/contracts/expiring")({
    validateSearch: (search) => parseListSearch(QueryExpiringContractSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.read),
    component: ExpiringContractShell,
});

function ExpiringContractShell() {
    return (
        <section>
            <h1>Kontrak Segera Habis</h1>
            <Link to="/employees">Daftar Karyawan</Link>
        </section>
    );
}
