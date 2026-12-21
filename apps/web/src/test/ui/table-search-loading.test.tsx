import { describe, expect, it, vi } from "vitest";
import { Route as activityLogRoute } from "@/app/(application)/activity-log";
import { activityLogQueries } from "@/features/activity-log/activity-log.queries";

const search = { search: "alpha", page: 2, take: 10 } as const;
type QueryOptions = { queryKey: readonly unknown[] };
type LoaderContext = { context: { queryClient: { query: (query: QueryOptions) => Promise<unknown> } }; deps: { search: typeof search } };
type RouteLoader = (input: LoaderContext) => unknown;

describe("searchable list route loaders", () => {
    it.each([
        ["Activity log", activityLogRoute, activityLogQueries.list(search)],
    ])("starts %s prefetch without returning its promise", async (_name, route, expectedQuery) => {
        let release!: () => void;
        const deferred = new Promise<void>((resolve) => { release = resolve; });
        const query = vi.fn((_options: QueryOptions) => deferred);
        const loader = route.options.loader as unknown as RouteLoader;
        const result = loader({
            context: { queryClient: { query } },
            deps: { search },
        });

        expect(result).toBeUndefined();
        expect(query).toHaveBeenCalledOnce();
        expect(query.mock.calls[0]?.[0].queryKey).toEqual(expectedQuery.queryKey);
        release();
    });
});
