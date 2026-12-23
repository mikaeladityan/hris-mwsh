import { queryOptions, skipToken } from "@tanstack/react-query";
import { importStatusPollInterval } from "@/lib/import-status-poll";
import { CALENDAR_KEY } from "./calendar.queries";
import * as sourceImportService from "./source-import.service";

const STALE_TIME = 30_000;

export const sourceImportQueries = {
    config: () =>
        queryOptions({
            queryKey: [...CALENDAR_KEY, "import", "source", "config"] as const,
            queryFn: () => sourceImportService.importConfig(),
            staleTime: STALE_TIME,
        }),
    /** Without an `import_id` the query does not run (`skipToken`). It polls until `completed` or `failed` (FD10, C-AC90). */
    status: (importId: string | null | undefined) =>
        queryOptions({
            queryKey: [...CALENDAR_KEY, "import", "source", "status", importId ?? null] as const,
            queryFn: importId ? () => sourceImportService.status(importId) : skipToken,
            refetchInterval: (query) => importStatusPollInterval(query.state),
            staleTime: 0,
            retry: (count, error) => !(error instanceof Error && "status" in error && error.status === 404) && count < 2,
        }),
};
