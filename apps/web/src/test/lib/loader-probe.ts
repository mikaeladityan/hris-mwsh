// Test support for the list route loaders (no `.test.` suffix: Vitest does not run this file).
import { QueryClient } from "@tanstack/react-query";
import type {
    DefaultError,
    InfiniteData,
    InfiniteQueryExecuteOptions,
    QueryExecuteOptions,
    QueryKey,
} from "@tanstack/react-query";

const BLOCKED_AFTER_MS = 50;

// A loader that waits for its list holds the navigation; after 300 ms the router shows the page
// skeleton. 50 ms is enough to tell a loader that returns at once from one that waits.
export async function loaderOutcome(run: () => unknown): Promise<"resolved" | "blocked"> {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const blocked = new Promise<"blocked">((resolve) => {
        timer = setTimeout(() => resolve("blocked"), BLOCKED_AFTER_MS);
    });
    const settled = new Promise<unknown>((resolve) => resolve(run())).then(() => "resolved" as const);
    try {
        return await Promise.race([settled, blocked]);
    } finally {
        clearTimeout(timer);
    }
}

export interface RecordedQuery {
    queryKey: QueryKey;
    staleTime: unknown;
    queryFn: unknown;
    initialPageParam?: unknown;
}

// A QueryClient whose `query` and `infiniteQuery` record their options and never resolve.
// A loader test passes it as `context.queryClient` and asserts the exact key.
export class RecordingQueryClient extends QueryClient {
    readonly queries: RecordedQuery[] = [];
    readonly infiniteQueries: RecordedQuery[] = [];

    override query<
        TQueryFnData,
        TError = DefaultError,
        TData = TQueryFnData,
        TQueryData = TQueryFnData,
        TQueryKey extends QueryKey = QueryKey,
        TPageParam = never,
    >(options: QueryExecuteOptions<TQueryFnData, TError, TData, TQueryData, TQueryKey, TPageParam>): Promise<TData> {
        this.queries.push({ queryKey: options.queryKey, staleTime: options.staleTime, queryFn: options.queryFn });
        return new Promise<TData>(() => {});
    }

    override infiniteQuery<
        TQueryFnData,
        TError = DefaultError,
        TData = InfiniteData<TQueryFnData>,
        TQueryKey extends QueryKey = QueryKey,
        TPageParam = unknown,
    >(
        options: InfiniteQueryExecuteOptions<TQueryFnData, TError, TData, TQueryKey, TPageParam>,
    ): Promise<Array<TData> extends Array<InfiniteData<TQueryFnData>> ? InfiniteData<TQueryFnData, TPageParam> : TData> {
        this.infiniteQueries.push({
            queryKey: options.queryKey,
            staleTime: options.staleTime,
            queryFn: options.queryFn,
            initialPageParam: options.initialPageParam,
        });
        return new Promise(() => {});
    }
}

export function recordingQueryClient(): RecordingQueryClient {
    return new RecordingQueryClient();
}
