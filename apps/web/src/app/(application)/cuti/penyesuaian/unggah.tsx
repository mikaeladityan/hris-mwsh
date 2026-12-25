import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { AdjustUploadWizard } from "@/features/leave/components/adjust-upload-wizard";
import { PERMISSIONS } from "@/shared/permissions";

// The wizard keeps no state in the URL: the preview is not stored on the page, so a reload returns to step 1.
export const Route = createFileRoute("/(application)/cuti/penyesuaian/unggah")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.leave.balanceAdjust),
    component: AdjustUploadWizard,
});
