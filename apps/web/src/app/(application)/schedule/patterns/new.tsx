import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { PatternForm } from "@/features/schedule/components/pattern-form";
import { WorkHoursForm } from "@/features/schedule/components/work-hours-form";
import { validatePatternNewSearch } from "@/features/schedule/pattern-new.search";
import { PERMISSIONS } from "@/shared/permissions";

export const Route = createFileRoute("/(application)/schedule/patterns/new")({
    validateSearch: validatePatternNewSearch,
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.manage),
    component: NewPatternPage,
});

function NewPatternPage() {
    const { form, salin } = Route.useSearch();
    return form === "lanjutan" ? <PatternForm /> : <WorkHoursForm copyFrom={salin} />;
}
