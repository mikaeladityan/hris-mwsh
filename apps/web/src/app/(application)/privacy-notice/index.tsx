import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { NoticeList } from "@/features/privacy-notice/components/notice-list";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";
import { QueryPrivacyNoticeVersionSchema } from "@hris/shared/privacy-notice/version.schema";

// The tab, the filters, and the page live in the URL (FD04).
export const Route = createFileRoute("/(application)/privacy-notice/")({
    validateSearch: (search) => parseListSearch(QueryPrivacyNoticeVersionSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.privacyNotice.read),
    component: NoticeList,
});
