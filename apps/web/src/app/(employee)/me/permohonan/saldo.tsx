import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { LeaveSaldoTab } from "@/features/leave/components/leave-saldo-tab";
import { leaveQueries } from "@/features/leave/leave.queries";
import { startInfiniteQuery, startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every account reads its own balances and history. No `requirePermission`; the
// API scopes both calls to the token. The history has no URL state (leave ui.md → List state in the URL): the cursor is
// opaque and stays in the query state.
export const Route = createFileRoute("/(employee)/me/permohonan/saldo")({
    loader: ({ context }) => {
        // The keys carry the account id (FS02): the loader starts the reads only after the shell loaded the account,
        // and never waits for them.
        const user = context.store.get(currentUserAtom);
        if (!user) return;
        startQuery(context.queryClient, leaveQueries.myBalances(user.id));
        startInfiniteQuery(context.queryClient, leaveQueries.myLedger(user.id));
    },
    component: LeaveSaldoTab,
});
