import { useEffect, useRef, type RefObject } from "react";

/** Start loading while the sentinel is still this far below the visible edge. */
const SENTINEL_ROOT_MARGIN = "200px";

/**
 * Calls `onLoadMore` once per intersection of `sentinelRef` with the root.
 * `root` null means the viewport. A latch allows one call per intersection: `isFetchingNextPage` renders true
 * only after the call, and a second call before that would cancel and restart the fetch. The latch opens again
 * when the sentinel reports not-intersecting or the observer is created again. The observer is created again when `loadedCount` changes,
 * so a first page shorter than the box keeps loading until the sentinel leaves the view.
 * No-op where IntersectionObserver is undefined (jsdom, old browsers): the fallback button remains.
 */
export function useLoadMoreSentinel({
    sentinelRef,
    rootRef,
    enabled,
    loadedCount,
    onLoadMore,
}: {
    sentinelRef: RefObject<HTMLElement | null>;
    rootRef?: RefObject<HTMLElement | null>;
    /** `hasNextPage && !isFetchingNextPage`. */
    enabled: boolean;
    loadedCount: number;
    onLoadMore: () => void;
}): void {
    const latestOnLoadMore = useRef(onLoadMore);
    useEffect(() => {
        latestOnLoadMore.current = onLoadMore;
    }, [onLoadMore]);

    useEffect(() => {
        const sentinel = sentinelRef.current;
        if (!enabled || !sentinel || typeof IntersectionObserver === "undefined") return;
        let called = false;
        const observer = new IntersectionObserver(
            (entries) => {
                if (!entries.some((entry) => entry.isIntersecting)) {
                    called = false;
                    return;
                }
                if (called) return;
                called = true;
                latestOnLoadMore.current();
            },
            { root: rootRef?.current ?? null, rootMargin: SENTINEL_ROOT_MARGIN },
        );
        observer.observe(sentinel);
        return () => observer.disconnect();
    }, [sentinelRef, rootRef, enabled, loadedCount]);
}
