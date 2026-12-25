import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeRealizationList } from "@/features/overtime/components/overtime-realization-list";
import { validateTabListSearch } from "@/features/overtime/overtime-tab.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/lembur/verifikasi/")({
    validateSearch: validateTabListSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle. The API takes either key.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, [PERMISSIONS.overtime.verify, PERMISSIONS.overtime.read]),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/lembur/verifikasi/" });
    return <OvertimeRealizationList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}
