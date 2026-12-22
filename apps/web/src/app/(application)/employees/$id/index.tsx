import { Link, createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

// Route shell (T33). T40 replaces the component with the object page of `employee/ui.md`.
// The `tab` and `as_of` search params of `organization/ui.md` come with T40 and T42 (no shared URL schema exists yet).
export const Route = createFileRoute("/(application)/employees/$id/")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.employee.read),
    component: EmployeeDetailShell,
});

function EmployeeDetailShell() {
    const { id } = Route.useParams();
    return (
        <section>
            <h1>Detail Karyawan</h1>
            <Link to="/employees">Daftar Karyawan</Link>
            <Link to="/employees/$id/assignments/new" params={{ id }}>
                Tambah Penempatan
            </Link>
        </section>
    );
}
