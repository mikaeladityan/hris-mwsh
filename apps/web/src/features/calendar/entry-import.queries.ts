import { queryOptions, skipToken } from "@tanstack/react-query";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import { CALENDAR_KEY } from "./calendar.queries";
import * as entryImportService from "./entry-import.service";

// `ui.md` → List loading mode: the config is a full read with staleTime 30 s. The status is never cached as fresh:
// it polls while the run is queued or active (FD10, C-AC86).
const STALE_TIME = 30_000;

export const entryImportQueries = {
    config: () =>
        queryOptions({
            queryKey: [...CALENDAR_KEY, "import", "entries", "config"] as const,
            queryFn: () => entryImportService.importConfig(),
            staleTime: STALE_TIME,
        }),
    /** Without an `import_id` the query does not run (`skipToken`); the run exists only after the execute answered 202. */
    status: (importId: string | null | undefined) =>
        queryOptions({
            queryKey: [...CALENDAR_KEY, "import", "entries", "status", importId ?? null] as const,
            queryFn: importId ? () => entryImportService.status(importId) : skipToken,
            refetchInterval: (query) => importStatusPollInterval(query.state),
            staleTime: 0,
            // A 404 means an unknown or expired run: the page returns to step 1, so a retry only delays it.
            retry: (count, error) => !(error instanceof Error && "status" in error && error.status === 404) && count < 2,
        }),
};
