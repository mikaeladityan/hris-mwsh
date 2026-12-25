import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/parameter/parameter.service", () => ({
    listVersions: vi.fn(),
}));

import * as parameterService from "@/features/settings/parameter/parameter.service";
import { loadNextVersion } from "@/features/settings/name-tidy/name-tidy.next-version";

const KEY = "name_tidy.rules";
const list = () => vi.mocked(parameterService.listVersions);
afterEach(() => vi.resetAllMocks());

const version = (id: string, effective_from: string) => ({ id, parameter_key: KEY, effective_from, status: "scheduled" });
const answer = (items: unknown[], page: number, take: number, total: number) => ({ items, total, page, take, query: {} }) as never;
const queries = () => list().mock.calls.map(([, query]) => query);
const scheduled = (page: number, take: number) => ({ scope_level: "global", status: "scheduled", page, take });

describe("loadNextVersion (AC169, ui.md → Summary \"Versi berikutnya\")", () => {
    it("shows the earliest date of two scheduled versions", async () => {
        list()
            .mockResolvedValueOnce(answer([version("a", "2027-02-01")], 1, 1, 2))
            .mockResolvedValueOnce(answer([version("a", "2027-02-01"), version("b", "2026-12-30")], 1, 100, 2));

        await expect(loadNextVersion()).resolves.toEqual({ kind: "date", effective_from: "2026-12-30" });
        expect(list().mock.calls[0]?.[0]).toBe(KEY);
        expect(queries()).toEqual([
            { scope_level: "global", status: "scheduled", page: 1, take: 1 },
            { scope_level: "global", status: "scheduled", page: 1, take: 100 },
        ]);
    });

    it("answers none for total 0 and makes no second call (the API needs page 1 or more)", async () => {
        list().mockResolvedValueOnce(answer([], 1, 1, 0));

        await expect(loadNextVersion()).resolves.toEqual({ kind: "none" });
        expect(list()).toHaveBeenCalledTimes(1);
    });

    it("answers unknown when total is above 10,000 and makes no second call", async () => {
        list().mockResolvedValueOnce(answer([version("a", "2027-01-01")], 1, 1, 10_001));

        await expect(loadNextVersion()).resolves.toEqual({ kind: "unknown" });
        expect(list()).toHaveBeenCalledTimes(1);
    });

    it("reads the last page of 100 for total 150", async () => {
        list()
            .mockResolvedValueOnce(answer([version("a", "2027-03-01")], 1, 1, 150))
            .mockResolvedValueOnce(
                answer(Array.from({ length: 50 }, (_, i) => version(`v${i}`, i === 7 ? "2026-12-31" : "2027-02-01")), 2, 100, 150),
            );

        await expect(loadNextVersion()).resolves.toEqual({ kind: "date", effective_from: "2026-12-31" });
        expect(queries()[1]).toEqual({ scope_level: "global", status: "scheduled", page: 2, take: 100 });
    });

    it("reads again once when items are empty but total is 101 (the two queries disagree)", async () => {
        list()
            .mockResolvedValueOnce(answer([version("a", "2027-03-01")], 1, 1, 101))
            .mockResolvedValueOnce(answer([], 2, 100, 101))
            .mockResolvedValueOnce(answer([version("z", "2026-12-30")], 2, 100, 101));

        await expect(loadNextVersion()).resolves.toEqual({ kind: "date", effective_from: "2026-12-30" });
        expect(list()).toHaveBeenCalledTimes(3);
        // ntfe-r1 s4-F1: both re-reads ask for page 2, not page 1.
        expect(list()).toHaveBeenNthCalledWith(1, KEY, scheduled(1, 1));
        expect(list()).toHaveBeenNthCalledWith(2, KEY, scheduled(2, 100));
        expect(list()).toHaveBeenNthCalledWith(3, KEY, scheduled(2, 100));
    });

    it("moves to page 2 when a version is added between the reads (100 → 101)", async () => {
        list()
            .mockResolvedValueOnce(answer([version("a", "2027-03-01")], 1, 1, 100))
            .mockResolvedValueOnce(answer(Array.from({ length: 100 }, (_, i) => version(`v${i}`, "2027-02-01")), 1, 100, 101))
            .mockResolvedValueOnce(answer([version("new", "2026-12-29")], 2, 100, 101));

        await expect(loadNextVersion()).resolves.toEqual({ kind: "date", effective_from: "2026-12-29" });
        expect(list()).toHaveBeenNthCalledWith(1, KEY, scheduled(1, 1));
        expect(list()).toHaveBeenNthCalledWith(2, KEY, scheduled(1, 100));
        expect(list()).toHaveBeenNthCalledWith(3, KEY, scheduled(2, 100));
    });

    it("answers unknown after a second mismatch", async () => {
        list()
            .mockResolvedValueOnce(answer([version("a", "2027-03-01")], 1, 1, 101))
            .mockResolvedValueOnce(answer([], 2, 100, 101))
            .mockResolvedValueOnce(answer([], 2, 100, 101));

        await expect(loadNextVersion()).resolves.toEqual({ kind: "unknown" });
        expect(list()).toHaveBeenCalledTimes(3);
        expect(list()).toHaveBeenNthCalledWith(2, KEY, scheduled(2, 100));
        expect(list()).toHaveBeenNthCalledWith(3, KEY, scheduled(2, 100));
    });

    it("answers none when the only version was cancelled between the reads (second total 0)", async () => {
        list()
            .mockResolvedValueOnce(answer([version("a", "2027-03-01")], 1, 1, 1))
            .mockResolvedValueOnce(answer([], 1, 100, 0));

        await expect(loadNextVersion()).resolves.toEqual({ kind: "none" });
        expect(list()).toHaveBeenCalledTimes(2);
        expect(list()).toHaveBeenNthCalledWith(2, KEY, scheduled(1, 100));
    });
});
