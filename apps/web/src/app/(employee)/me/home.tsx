import { createFileRoute } from "@tanstack/react-router";
import { attendanceQueries } from "@/features/attendance/attendance.queries";
import { currentUserAtom } from "@/features/auth/auth.store";
import { HomePage } from "@/features/home/components/home-page";
import { ownAnnouncementQueries } from "@/features/me/announcement/announcement.queries";
import { redirectAccountWithoutEmployee } from "@/features/me/profile-route";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): every read is scoped to the token. An account without an `employee_id` goes to `/account` (BR64).
export const Route = createFileRoute("/(employee)/me/home")({
  beforeLoad: ({ context }) => redirectAccountWithoutEmployee(context.store, "/account"),
  loader: ({ context }) => {
    // The loader starts the reads only after the shell loaded the account and never waits for them.
    const user = context.store.get(currentUserAtom);
    if (!user) return;
    startQuery(context.queryClient, attendanceQueries.today(user.id));
    startQuery(context.queryClient, ownAnnouncementQueries.pending());
  },
  component: HomePage,
});
