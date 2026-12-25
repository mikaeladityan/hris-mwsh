import { createFileRoute } from "@tanstack/react-router";
import { meAddressQueries } from "@/features/me/address/address.queries";
import { MeAddressListPage } from "@/features/me/address/components";
import { redirectAccountWithoutEmployee } from "@/features/me/profile-route";

export const Route = createFileRoute("/(employee)/me/address")({
    beforeLoad: ({ context }) => redirectAccountWithoutEmployee(context.store, "/account/address"),
    loader: ({ context }) =>
        context.queryClient.query({ ...meAddressQueries.list(), staleTime: "static" }),
    component: () => <MeAddressListPage compact />,
    pendingComponent: () => <div className="p-8 text-center text-muted-foreground">Memuat alamat...</div>,
});
