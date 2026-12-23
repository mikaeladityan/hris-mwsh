import { queryOptions, skipToken } from "@tanstack/react-query";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import { SCHEDULE_KEY } from "../schedule.queries";
import * as importService from "./import.service";

// The config is a full read with staleTime 30 s. The status is never cached as fresh: it polls while the run is queued
// or active (FD10). Each key carries the account id (FS02), as the other schedule keys do.
const STALE_TIME = 30_000;

export const assignmentImportQueries = {
    config: (accountScope: string) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "import", "config"] as const,
            queryFn: () => importService.importConfig(),
            staleTime: STALE_TIME,
        }),
    /** Without an `import_id` the query does not run (`skipToken`); the run exists only after the execute answered 202. */
    status: (accountScope: string, importId: string | null | undefined) =>
        queryOptions({
            queryKey: [...SCHEDULE_KEY, accountScope, "import", "status", importId ?? null] as const,
            queryFn: importId ? () => importService.status(importId) : skipToken,
            refetchInterval: (query) => importStatusPollInterval(query.state),
            staleTime: 0,
            // A 404 means an unknown or expired run: the page returns to step 1, so a retry only delays it.
            retry: (count, error) => !(error instanceof Error && "status" in error && error.status === 404) && count < 2,
        }),
};
