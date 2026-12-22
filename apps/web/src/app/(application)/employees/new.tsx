import { Link, createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

// Route shell (T33). T39 replaces the component with the create form of `employee/ui.md`.
export const Route = createFileRoute("/(application)/employees/new")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.manage),
    component: EmployeeCreateShell,
});

function EmployeeCreateShell() {
    return (
        <section>
            <h1>Karyawan Baru</h1>
            <Link to="/employees">Daftar Karyawan</Link>
        </section>
    );
}
