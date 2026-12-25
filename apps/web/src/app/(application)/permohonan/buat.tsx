import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PermohonanHrCreate } from "@/features/permohonan/components/permohonan-hr-create";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/permohonan/buat")({
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.permohonan.createOnbehalf),
    component: PermohonanHrCreate,
});
