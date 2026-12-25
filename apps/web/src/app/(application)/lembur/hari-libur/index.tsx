import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeHolidayList } from "@/features/overtime/components/overtime-holiday-list";
import { validateTabListSearch } from "@/features/overtime/overtime-tab.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/lembur/hari-libur/")({
    validateSearch: validateTabListSearch,
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.overtime.holidayWorkValidate, PERMISSIONS.overtime.read]),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/lembur/hari-libur/" });
    return <OvertimeHolidayList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}
