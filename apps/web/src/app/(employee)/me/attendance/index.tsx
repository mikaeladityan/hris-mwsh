import { createFileRoute } from "@tanstack/react-router";
import { currentUserAtom } from "@/features/auth/auth.store";
import { attendanceQueries } from "@/features/attendance/attendance.queries";
import { AttendanceTodayPage } from "@/features/attendance/components/today/attendance-today-page";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service, the A13 exception): every account punches its own rows. No permission guard;
// the API reads the employee from the token.
export const Route = createFileRoute("/(employee)/me/attendance/")({
  loader: ({ context }) => {
    // The loader starts the read only after the shell loaded the account (the key carries its id) and never waits for it.
    const user = context.store.get(currentUserAtom);
    if (user) startQuery(context.queryClient, attendanceQueries.today(user.id));
  },
  component: AttendanceTodayPage,
});
