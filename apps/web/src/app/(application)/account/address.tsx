import { createFileRoute } from "@tanstack/react-router";
import { meAddressQueries } from "@/features/me/address/address.queries";
import { MeAddressListPage } from "@/features/me/address/components";
import { redirectAccountWithEmployee } from "@/features/me/profile-route";

export const Route = createFileRoute("/(application)/account/address")({
    beforeLoad: ({ context }) => redirectAccountWithEmployee(context.store, "/me/address"),
    loader: ({ context }) =>
        context.queryClient.query({ ...meAddressQueries.list(), staleTime: "static" }),
    component: MeAddressListPage,
    pendingComponent: () => <div className="p-8 text-center text-muted-foreground">Memuat alamat...</div>,
});
