import { Link, createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PERMISSIONS } from "@/shared/permissions";

// Route shell (T33). T45 replaces the component with the Data Master screen of `organization/ui.md`.
// A static sibling of `$list.tsx`: the router matches it first, so `requireMasterDataList` never sees `contract-types`.
export const Route = createFileRoute("/(application)/system-settings/master-data/contract-types")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.masterData.manage),
    component: ContractTypeShell,
});

function ContractTypeShell() {
    return (
        <section>
            <h1>Jenis Kontrak</h1>
            <Link to="/system-settings">Pengaturan</Link>
        </section>
    );
}
