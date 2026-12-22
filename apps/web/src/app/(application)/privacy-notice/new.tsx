import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { NoticeForm } from "@/features/privacy-notice/components/notice-form";
import { PERMISSIONS } from "@/shared/permissions";

// Only an author opens the form (`privacy-notice:manage`).
export const Route = createFileRoute("/(application)/privacy-notice/new")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.privacyNotice.manage),
    component: () => <NoticeForm />,
});
