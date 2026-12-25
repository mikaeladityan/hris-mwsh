import { createFileRoute } from "@tanstack/react-router";
import { meQueries } from "@/features/me/me.queries";
import { AccountHubPage } from "@/features/me/components/account-hub";
import { redirectAccountWithoutEmployee } from "@/features/me/profile-route";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): the shell guard of `(employee)/route.tsx` is the only permission-free guard.
// An account without an `employee_id` goes to `/account` (BR30, AC58).
export const Route = createFileRoute("/(employee)/me/")({
    beforeLoad: ({ context }) => redirectAccountWithoutEmployee(context.store, "/account"),
    // The menu never waits: the name comes from the session, and this read adds the photo.
    loader: ({ context }) => startQuery(context.queryClient, meQueries.profile()),
    component: AccountHubPage,
});
