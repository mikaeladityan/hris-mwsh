import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/schedule/schedule.service", () => ({
    listPatterns: vi.fn(),
    patternDetail: vi.fn(),
    listAssignments: vi.fn(),
    lookupEmployees: vi.fn(),
    listRosters: vi.fn(),
    rosterDetail: vi.fn(),
    rosterCandidates: vi.fn(),
    mySchedule: vi.fn(),
}));

import {
    SCHEDULE_KEY,
    SCHEDULE_LIST_STALE_TIME,
    SCHEDULE_LIST_TAKE,
    SCHEDULE_MINE_STALE_TIME,
    scheduleQueries,
} from "@/features/schedule/schedule.queries";
import * as scheduleService from "@/features/schedule/schedule.service";

const ID = "11111111-1111-4111-8111-111111111111";

describe("scheduleQueries keys (FD05, FS02)", () => {
    it("nest every key under the schedule root and carry the account scope", () => {
        const keys = [
            scheduleQueries.patterns("a1", {}).queryKey,
            scheduleQueries.pattern("a1", ID).queryKey,
            scheduleQueries.assignments("a1", {}).queryKey,
            scheduleQueries.employeeLookup("a1", {} as never).queryKey,
            scheduleQueries.rosters("a1", {}).queryKey,
            scheduleQueries.roster("a1", ID).queryKey,
            scheduleQueries.rosterCandidates("a1", ID).queryKey,
            scheduleQueries.mine("a1").queryKey,
        ];
        for (const key of keys) expect(key.slice(0, 2)).toEqual([...SCHEDULE_KEY, "a1"]);
    });

    it("split the key by account, so a later session never reads earlier rows", () => {
        expect(scheduleQueries.rosters("a1", {}).queryKey).not.toEqual(scheduleQueries.rosters("a2", {}).queryKey);
    });

    it("split the list key by filter and page", () => {
        expect(scheduleQueries.patterns("a1", { page: 1 }).queryKey).not.toEqual(scheduleQueries.patterns("a1", { page: 2 }).queryKey);
        expect(scheduleQueries.roster("a1", ID, { revision: 1 }).queryKey).not.toEqual(scheduleQueries.roster("a1", ID, { revision: 2 }).queryKey);
    });
});

describe("scheduleQueries list modes (schedule/ui.md → List mode, AC58)", () => {
    it("keeps the paged lists 30 s fresh with page size 25", () => {
        expect(SCHEDULE_LIST_TAKE).toBe(25);
        expect(scheduleQueries.patterns("a1", {}).staleTime).toBe(SCHEDULE_LIST_STALE_TIME);
        expect(scheduleQueries.assignments("a1", {}).staleTime).toBe(30_000);
        expect(scheduleQueries.rosters("a1", {}).staleTime).toBe(30_000);
    });

    it("never caches the roster board beyond the open page", () => {
        expect(scheduleQueries.roster("a1", ID).staleTime).toBe(0);
        expect(scheduleQueries.rosterCandidates("a1", ID).staleTime).toBe(0);
    });

    it("keeps Jadwal Saya 60 s fresh", () => {
        expect(scheduleQueries.mine("a1").staleTime).toBe(SCHEDULE_MINE_STALE_TIME);
        expect(SCHEDULE_MINE_STALE_TIME).toBe(60_000);
    });
});

describe("scheduleQueries queryFn calls the service with the params", () => {
    it("passes the list params and the id", async () => {
        const ctx = {} as never;
        await scheduleQueries.patterns("a1", { page: 3 }).queryFn?.(ctx);
        await scheduleQueries.pattern("a1", ID).queryFn?.(ctx);
        await scheduleQueries.roster("a1", ID, { revision: 2 }).queryFn?.(ctx);
        await scheduleQueries.mine("a1", { from: "2026-01-01" }).queryFn?.(ctx);
        expect(vi.mocked(scheduleService.listPatterns).mock.calls).toEqual([[{ page: 3 }]]);
        expect(vi.mocked(scheduleService.patternDetail).mock.calls).toEqual([[ID]]);
        expect(vi.mocked(scheduleService.rosterDetail).mock.calls).toEqual([[ID, { revision: 2 }]]);
        expect(vi.mocked(scheduleService.mySchedule).mock.calls).toEqual([[{ from: "2026-01-01" }]]);
    });
});
