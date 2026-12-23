import { createFileRoute } from "@tanstack/react-router";
import type { RouterContext } from "@/app/__root";
import { requirePermission } from "@/features/auth/require-permission";
import { EntryImportWizard } from "@/features/calendar/components/entry-import-wizard";
import { QueryEntryImportSchema } from "@/features/calendar/entry-import-search";
import { parseListSearch } from "@/lib/list-search";
import { PERMISSIONS } from "@/shared/permissions";

// `import_id` lives in the URL after the execute, so a reload returns to the step of the run (FD04, C-AC86). Only a maker opens it.
export const Route = createFileRoute("/(application)/calendar/changes/import")({
    validateSearch: (search) => parseListSearch(QueryEntryImportSchema, search),
    // The typed parameter keeps the router from inferring `context` and the SSR result check in a circle.
    beforeLoad: ({ context }: { context: RouterContext }) => requirePermission(context.store, PERMISSIONS.calendar.manage),
    component: EntryImportWizard,
});
