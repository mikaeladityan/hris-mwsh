import type { Query, QueryClient, QueryKey } from "@tanstack/react-query";

export type QueryRefreshType = "active" | "all";

/**
 * Starts the fetch of one target and tells whether that very fetch produced the data. TanStack Query lets another
 * caller replace a running fetch (`refetchQueries`, a second refresh): the promise of the first caller then follows the
 * replacement. Each fetch carries its own `meta` object, and the query keeps the `meta` of the fetch that ran last. The
 * state is read the moment this fetch settles: only when it still holds this object, the fetch was started by this call
 * and was not replaced. Nothing outlives the call, so the cache keeps no entry of its own.
 */
function startFetch(query: Query): Promise<boolean> {
    const own = {};
    const dataUpdateCount = query.state.dataUpdateCount;
    // The result of this very fetch, with a rejection handler from the start: a paused fetch that a later refresh
    // cancels never raises an unhandled CancelledError.
    const fetching = query.fetch(undefined, { meta: own }).then(
        () => query.state.fetchMeta === own &&
            query.state.status === "success" &&
            query.state.fetchStatus === "idle" &&
            query.state.dataUpdateCount > dataUpdateCount,
        () => false,
    );
    // A fetch that waits for the network (offline) is not awaited: like `refetchQueries`, the refresh ends and the
    // target counts as not fresh. The handler above stays on the fetch, so its later cancellation raises nothing.
    return query.state.fetchStatus === "paused" ? Promise.resolve(false) : fetching;
}

/**
 * Refetch the exact cached targets and report fresh only when every target's own fetch settled successfully.
 * Every available target is refetched. A target that is missing, disabled or static (`staleTime: "static"`, which
 * `refetchQueries` never refetches) only makes the overall result not fresh.
 * A fetch that is already running is cancelled first, so the refetch always sends a new request: a read that started
 * before the write cannot pass for a read of the state after it. A target whose fetch another caller replaced, or that
 * joined the fetch of a second refresh, does not count: only a fetch this call started counts for it.
 */
export async function refetchQueryTargetsFresh(
    queryClient: QueryClient,
    queryKeys: readonly QueryKey[],
    type: QueryRefreshType = "all",
): Promise<boolean> {
    if (queryKeys.length === 0) return true;

    const queriesByKey = queryKeys.map((queryKey) =>
        queryClient.getQueryCache().findAll({ queryKey, exact: true, type }).filter((query) => !query.isDisabled() && !query.isStatic()),
    );
    const complete = queriesByKey.every((queries) => queries.length > 0);
    const queries = [...new Set(queriesByKey.flat())];

    await Promise.allSettled(queries.map((query) => queryClient.cancelQueries({ queryKey: query.queryKey, exact: true, type })));
    const results = await Promise.all(queries.map((query) => startFetch(query)));

    return complete && results.every(Boolean);
}
