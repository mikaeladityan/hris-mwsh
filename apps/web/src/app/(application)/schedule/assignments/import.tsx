import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { AssignmentImportWizard } from "@/features/schedule/import/components/assignment-import-wizard";
import { QueryAssignmentImportSchema } from "@/features/schedule/import/import-search";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

// `import_id` lives in the URL after the execute, so a reload returns to the loader or the result. Only `schedule:manage` opens it.
export const Route = createFileRoute("/(application)/schedule/assignments/import")({
    validateSearch: (search) => parseListSearch(QueryAssignmentImportSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.schedule.manage),
    component: AssignmentImportWizard,
});
