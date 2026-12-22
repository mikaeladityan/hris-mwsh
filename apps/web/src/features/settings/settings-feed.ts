import { infiniteQueryOptions, type InfiniteData } from "@tanstack/react-query";
import { nextListPage } from "@hris/shared/lib/boundary";
import { SETTINGS_LIST_STALE_TIME } from "./settings-keys";

/** The filters of an infinite Settings list: the query of the endpoint without `page` and `take`. */
export type SettingsFeedFilters<TQuery> = Omit<TQuery, "page" | "take">;

/**
 * One infinite list of Settings (Q18): page param from 1, the screen page size, the default `maxPages`,
 * `staleTime` 30 s. The caller names the key under its feature root and the service call of one page.
 */
export function settingsFeed<TPage extends { page: number; take: number; total: number }>(
    queryKey: readonly unknown[],
    take: number,
    fetchPage: (paging: { page: number; take: number }) => Promise<TPage>,
) {
    return infiniteQueryOptions({
        queryKey,
        initialPageParam: 1,
        queryFn: ({ pageParam }) => fetchPage({ page: pageParam, take }),
        getNextPageParam: (last) => nextListPage(last),
        staleTime: SETTINGS_LIST_STALE_TIME,
    });
}

/** The rows of every loaded page, and the server total of the last page. */
export function feedRows<TItem>(data: InfiniteData<{ items: TItem[]; total: number }> | undefined): { rows: TItem[]; total: number } {
    const pages = data?.pages ?? [];
    return { rows: pages.flatMap((page) => page.items), total: pages.at(-1)?.total ?? 0 };
}
