import { createFileRoute } from "@tanstack/react-router";
import { MySchedulePage } from "@/features/schedule/components/my-schedule-page";
import { scheduleQueries } from "@/features/schedule/schedule.queries";
import { currentUserAtom } from "@/features/auth/auth.store";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every account reads its own 14 days. No `requirePermission`; the API scopes the call to the token.
export const Route = createFileRoute("/(employee)/me/schedule")({
    loader: ({ context }) => {
        // The loader starts the read only after the shell loaded the account (the key carries its id) and never waits for it.
        const user = context.store.get(currentUserAtom);
        if (user) startQuery(context.queryClient, scheduleQueries.mine(user.id));
    },
    component: MySchedulePage,
});
