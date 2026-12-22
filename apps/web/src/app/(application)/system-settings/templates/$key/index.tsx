import { createFileRoute } from "@tanstack/react-router";
import { requirePermission } from "@/features/auth/require-permission";
import { TemplateDetail } from "@/features/settings/template/components/template-detail";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/system-settings/templates/$key/")({
    beforeLoad: ({ context }) => requirePermission(context.store, PERMISSIONS.settings.read),
    component: TemplateDetailPage,
});

function TemplateDetailPage() {
    const { key } = Route.useParams();
    return <TemplateDetail templateKey={key} />;
}
