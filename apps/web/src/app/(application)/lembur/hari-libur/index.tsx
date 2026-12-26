import { createFileRoute, useNavigate } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { currentUserAtom } from "@/features/auth/auth.store";
import { requirePermission } from "@/features/auth/require-permission";
import { OvertimeHolidayList } from "@/features/overtime/components/overtime-holiday-list";
import { overtimeQueries } from "@/features/overtime/overtime.queries";
import { toTabListQuery, validateTabListSearch } from "@/features/overtime/overtime-tab.search";
import { startQuery } from "@/lib/loader-prefetch";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/lembur/hari-libur/")({
    validateSearch: validateTabListSearch,
    loaderDeps: ({ search }) => ({ search }),
    // The list never waits: the table shows its own loading and error state (FD05). Skipped while `/me` has not loaded.
    loader: ({ context, deps }) => {
        const user = context.store.get(currentUserAtom);
        if (user) startQuery(context.queryClient, overtimeQueries.holidayWork(user.id, toTabListQuery(deps.search)));
    },
    beforeLoad: ({ context }: { context: RouterContext }) =>
        requirePermission(context.store, [PERMISSIONS.overtime.holidayWorkValidate, PERMISSIONS.overtime.read]),
    component: ListPage,
});

function ListPage() {
    const search = Route.useSearch();
    const navigate = useNavigate({ from: "/lembur/hari-libur/" });
    return <OvertimeHolidayList search={search} onSearch={(next) => void navigate({ search: next, replace: true })} />;
}
