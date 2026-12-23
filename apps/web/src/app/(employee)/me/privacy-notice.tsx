import { createFileRoute } from "@tanstack/react-router";
import { EmployeeNoticePage } from "@/features/privacy-notice/components/employee-notice-page";
import { privacyNoticeQueries } from "@/features/privacy-notice/privacy-notice.queries";
import { startQuery } from "@/lib/loader-prefetch";

// Authenticated-only (S01 self-service): any active account may open it. The API answers by the employee of the token and
// has no permission key. The page has no URL state.
export const Route = createFileRoute("/(employee)/me/privacy-notice")({
    loader: ({ context }) => startQuery(context.queryClient, privacyNoticeQueries.mine()),
    component: EmployeeNoticePage,
});
