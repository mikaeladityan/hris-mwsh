import type {
    DefaultError,
    InfiniteQueryExecuteOptions,
    QueryClient,
    QueryExecuteOptions,
    QueryKey,
} from "@tanstack/react-query";

// A list loader starts the list request and returns at once. The router then does not wait for it,
// so a search, filter, sort, or page change keeps the page and only the table area shows its own
// loading and error state (DS-M04). The error is not lost: the failed query stays in the cache and
// the table hook reads it (BR3). The loader never returns the promise (FD05).
//
// `staleTime: "static"` fetches only when the cache holds no data. `revalidate: true` keeps the
// `staleTime` of the factory instead, for a factory with `staleTime: 0` whose cached answer must
// still be read again in the background.

export function startQuery<
    TQueryFnData,
    TError = DefaultError,
    TData = TQueryFnData,
    TQueryData = TQueryFnData,
    TQueryKey extends QueryKey = QueryKey,
    TPageParam = never,
>(
    queryClient: Pick<QueryClient, "query">,
    options: QueryExecuteOptions<TQueryFnData, TError, TData, TQueryData, TQueryKey, TPageParam>,
    { revalidate = false }: { revalidate?: boolean } = {},
): void {
    const execute = revalidate ? options : { ...options, staleTime: "static" as const };
    void queryClient.query(execute).catch(() => undefined);
}

export function startInfiniteQuery<
    TQueryFnData,
    TError = DefaultError,
    TData = TQueryFnData,
    TQueryKey extends QueryKey = QueryKey,
    TPageParam = unknown,
>(
    queryClient: Pick<QueryClient, "infiniteQuery">,
    options: InfiniteQueryExecuteOptions<TQueryFnData, TError, TData, TQueryKey, TPageParam>,
): void {
    void queryClient.infiniteQuery({ ...options, staleTime: "static" }).catch(() => undefined);
}
