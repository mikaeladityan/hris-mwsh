import { describe, expect, test } from "bun:test";
import { chunk } from "../../lib/utils/chunk.js";

const ids = (count: number): string[] => Array.from({ length: count }, (_, i) => `id-${i + 1}`);

describe("chunk", () => {
    test("splits 2,500 ids with size 1000 into batches of 1000, 1000, and 500 in order", () => {
        const input = ids(2500);

        const batches = chunk(input, 1000);

        expect(batches.map((batch) => batch.length)).toEqual([1000, 1000, 500]);
        expect(batches.flat()).toEqual(input);
        expect(batches[0]).toEqual(input.slice(0, 1000));
        expect(batches[1]).toEqual(input.slice(1000, 2000));
        expect(batches[2]).toEqual(input.slice(2000));
    });

    test("returns no batch for an empty list", () => {
        expect(chunk([], 1000)).toEqual([]);
    });

    test("returns one batch for exactly 1000 ids", () => {
        const input = ids(1000);

        expect(chunk(input, 1000)).toEqual([input]);
    });

    test("returns two batches for 1001 ids: 1000 and 1", () => {
        const input = ids(1001);

        const batches = chunk(input, 1000);

        expect(batches.map((batch) => batch.length)).toEqual([1000, 1]);
        expect(batches[1]).toEqual(["id-1001"]);
    });

    test("throws for size 0", () => {
        expect(() => chunk(ids(3), 0)).toThrow();
    });

    test("throws for a negative size", () => {
        expect(() => chunk(ids(3), -1)).toThrow();
    });

    test("throws for a non-integer size", () => {
        expect(() => chunk(ids(3), 2.5)).toThrow();
    });

    test("does not mutate the input array", () => {
        const input = ids(2500);
        const snapshot = [...input];

        chunk(input, 1000);

        expect(input).toEqual(snapshot);
    });
});
