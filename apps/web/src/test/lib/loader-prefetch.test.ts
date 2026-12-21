import { QueryClient, infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { startInfiniteQuery, startQuery } from "@/lib/loader-prefetch";
import { loaderOutcome, recordingQueryClient } from "./loader-probe";

const unhandled: unknown[] = [];
const onUnhandled = (reason: unknown): void => {
    unhandled.push(reason);
};

function makeClient(): QueryClient {
    return new QueryClient({ defaultOptions: { queries: { retry: false } } });
}

afterEach(() => {
    process.off("unhandledRejection", onUnhandled);
    unhandled.length = 0;
});

// A rejected list request must reach the table, not the loader and not the process.
async function expectNoUnhandledRejection(settle: () => Promise<unknown>): Promise<void> {
    process.on("unhandledRejection", onUnhandled);
    await settle();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(unhandled).toEqual([]);
}

describe("startQuery", () => {
    it("returns undefined and starts one query while the list never resolves", async () => {
        const client = recordingQueryClient();
        const options = queryOptions({ queryKey: ["list", { search: "alpha" }], queryFn: async () => ["row"] });

        expect(startQuery(client, options)).toBeUndefined();

        expect(client.queries).toHaveLength(1);
        expect(client.queries[0]?.queryKey).toEqual(["list", { search: "alpha" }]);
        expect(client.infiniteQueries).toHaveLength(0);
    });

    it("the default call without a third argument adds staleTime static", () => {
        const client = recordingQueryClient();
        const options = queryOptions({ queryKey: ["list"], queryFn: async () => [], staleTime: 0 });

        expect(startQuery(client, options)).toBeUndefined();

        expect(client.queries).toHaveLength(1);
        expect(client.queries[0]).toMatchObject({ queryKey: ["list"], staleTime: "static" });
    });

    it("an empty options object also adds staleTime static", () => {
        const client = recordingQueryClient();

        startQuery(client, queryOptions({ queryKey: ["list"], queryFn: async () => [], staleTime: 0 }), {});

        expect(client.queries[0]?.staleTime).toBe("static");
    });

    it("keeps every option of the factory and adds staleTime static after them", () => {
        const client = recordingQueryClient();
        const queryFn = async (): Promise<string[]> => [];
        const options = queryOptions({ queryKey: ["list"], queryFn, staleTime: 0 });

        startQuery(client, options);

        expect(client.queries[0]).toMatchObject({ queryKey: ["list"], staleTime: "static" });
        expect(client.queries[0]?.queryFn).toBe(queryFn);
    });

    it("revalidate keeps the staleTime of the factory", () => {
        const client = recordingQueryClient();

        startQuery(client, queryOptions({ queryKey: ["grid"], queryFn: async () => [], staleTime: 0 }), { revalidate: true });
        startQuery(client, queryOptions({ queryKey: ["grid"], queryFn: async () => [], staleTime: 5_000 }), { revalidate: true });
        startQuery(client, queryOptions({ queryKey: ["grid"], queryFn: async () => [] }), { revalidate: true });

        expect(client.queries.map((entry) => entry.staleTime)).toEqual([0, 5_000, undefined]);
    });

    it("fetches a missing list once and skips a cached list (static)", async () => {
        const client = makeClient();
        const queryFn = vi.fn(async () => ["row"]);
        const options = queryOptions({ queryKey: ["list", 1], queryFn, staleTime: 0 });

        startQuery(client, options);
        await vi.waitFor(() => expect(client.getQueryData(["list", 1])).toEqual(["row"]));
        startQuery(client, options);
        await new Promise((resolve) => setTimeout(resolve, 20));

        expect(queryFn).toHaveBeenCalledTimes(1);
    });

    it("revalidate fetches a cached list again when the factory staleTime is 0", async () => {
        const client = makeClient();
        const queryFn = vi.fn(async () => ["fresh"]);
        client.setQueryData(["grid"], ["cached"]);

        startQuery(client, queryOptions({ queryKey: ["grid"], queryFn, staleTime: 0 }), { revalidate: true });

        await vi.waitFor(() => expect(client.getQueryData(["grid"])).toEqual(["fresh"]));
        expect(queryFn).toHaveBeenCalledTimes(1);
    });

    it("swallows a rejected request and leaves the error in the cache for the table", async () => {
        const client = makeClient();
        const options = queryOptions({
            queryKey: ["list", "fail"],
            queryFn: async (): Promise<string[]> => {
                throw new Error("HTTP 500");
            },
        });

        await expectNoUnhandledRejection(async () => {
            expect(startQuery(client, options)).toBeUndefined();
            await vi.waitFor(() => expect(client.getQueryState(["list", "fail"])?.status).toBe("error"));
        });
    });

    it("swallows a rejection also when the revalidate form is used", async () => {
        const client = makeClient();
        const options = queryOptions({
            queryKey: ["grid", "fail"],
            queryFn: async (): Promise<string[]> => {
                throw new Error("HTTP 500");
            },
            staleTime: 0,
        });

        await expectNoUnhandledRejection(async () => {
            startQuery(client, options, { revalidate: true });
            await vi.waitFor(() => expect(client.getQueryState(["grid", "fail"])?.status).toBe("error"));
        });
    });
});

describe("startInfiniteQuery", () => {
    const feed = (queryFn: () => Promise<number[]>) =>
        infiniteQueryOptions({
            queryKey: ["feed", { tab: "all" }],
            queryFn,
            initialPageParam: 1,
            getNextPageParam: () => undefined,
            staleTime: 0,
        });

    it("returns undefined and starts one infinite query with staleTime static", () => {
        const client = recordingQueryClient();

        expect(startInfiniteQuery(client, feed(async () => [1]))).toBeUndefined();

        expect(client.infiniteQueries).toHaveLength(1);
        expect(client.infiniteQueries[0]).toMatchObject({ queryKey: ["feed", { tab: "all" }], staleTime: "static", initialPageParam: 1 });
        expect(client.queries).toHaveLength(0);
    });

    it("fetches the first page once and swallows a rejection", async () => {
        const client = makeClient();
        const queryFn = vi.fn(async (): Promise<number[]> => [1, 2]);

        startInfiniteQuery(client, feed(queryFn));
        await vi.waitFor(() => expect(client.getQueryData(["feed", { tab: "all" }])).toBeDefined());
        expect(queryFn).toHaveBeenCalledTimes(1);

        const failing = makeClient();
        await expectNoUnhandledRejection(async () => {
            startInfiniteQuery(
                failing,
                feed(async () => {
                    throw new Error("HTTP 500");
                }),
            );
            await vi.waitFor(() => expect(failing.getQueryState(["feed", { tab: "all" }])?.status).toBe("error"));
        });
    });
});

describe("loaderOutcome", () => {
    it("is resolved for a loader that returns at once", async () => {
        expect(await loaderOutcome(() => undefined)).toBe("resolved");
        expect(await loaderOutcome(async () => "data")).toBe("resolved");
    });

    it("is blocked for a loader that waits for a query that never resolves", async () => {
        expect(await loaderOutcome(() => new Promise<never>(() => {}))).toBe("blocked");
    });

    it("is blocked when the loader returns the pending list promise", async () => {
        const client = recordingQueryClient();
        const options = queryOptions({ queryKey: ["list"], queryFn: async () => [] });

        expect(await loaderOutcome(() => client.query(options))).toBe("blocked");
        expect(await loaderOutcome(() => startQuery(client, options))).toBe("resolved");
    });
});
