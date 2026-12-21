import { useCallback, useEffect, useRef, useState } from "react";
import { useNavigate, useRouterState } from "@tanstack/react-router";

type SearchRecord = Record<string, unknown>;
/** TanStack's `navigate({ search })` reducer type, widened for a route-agnostic helper. */
type SearchOption = Parameters<ReturnType<typeof useNavigate>>[0]["search"];

export function useDebounce<T>(value: T, delay = 500) {
    const [debounced, setDebounced] = useState(value);

    useEffect(() => {
        const timer = setTimeout(() => setDebounced(value), delay);
        return () => clearTimeout(timer);
    }, [value, delay]);

    return debounced;
}

/** Keep user debounce separate from external URL navigation, including pending edits. */
export function useDebouncedUrlInput(urlValue: string, onCommit: (value: string) => void) {
    const [input, setInput] = useState(urlValue);
    const observedUrl = useRef(urlValue);
    const selfNavigation = useRef<string | null>(null);
    const externalSync = useRef<string | null>(null);
    const debounced = useDebounce(input, 500);
    const setValue = useCallback((value: string) => {
        externalSync.current = null;
        setInput(value);
    }, []);
    useEffect(() => {
        if (urlValue === observedUrl.current) return;
        observedUrl.current = urlValue;
        if (urlValue === selfNavigation.current) {
            selfNavigation.current = null;
            return;
        }
        selfNavigation.current = null;
        externalSync.current = urlValue;
        setInput(urlValue);
    }, [urlValue]);
    useEffect(() => {
        if (externalSync.current !== null) {
            if (debounced === externalSync.current) externalSync.current = null;
            return;
        }
        if (debounced !== input || debounced === urlValue) return;
        selfNavigation.current = debounced;
        onCommit(debounced);
    }, [debounced, input, urlValue, onCommit]);
    return { value: input, setValue, debounced };
}

/**
 * URL search-param helper on top of TanStack Router. `set`/`batchSet` merge into
 * the current search and replace history (no scroll jump); empty/undefined values
 * are stripped so the URL stays clean. Route-agnostic, so the search reducer is
 * cast to TanStack's expected type.
 */
export function useQueryParams() {
    const navigate = useNavigate();
    const search = useRouterState({ select: (s) => s.location.search }) as SearchRecord;

    const get = (key: string): string | null => {
        const value = search[key];
        return value === undefined || value === null ? null : String(value);
    };

    const set = (key: string, value?: string) => {
        navigate({
            replace: true,
            search: ((prev: SearchRecord) => ({
                ...prev,
                [key]: value === undefined || value === "" ? undefined : value,
            })) as SearchOption,
        });
    };

    const batchSet = (updates: Record<string, string | undefined>) => {
        navigate({
            replace: true,
            search: ((prev: SearchRecord) => ({ ...prev, ...updates })) as SearchOption,
        });
    };

    return { get, set, batchSet, search };
}
