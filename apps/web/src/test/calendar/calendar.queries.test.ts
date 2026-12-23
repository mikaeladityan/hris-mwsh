import { describe, expect, it } from "vitest";
import { CALENDAR_KEY, calendarQueries, nextSourceRunPoll, SOURCE_RUN_POLL_MS } from "@/features/calendar/calendar.queries";
import type { ResponseCalendarSourceRunDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";
const STALE = 30_000;

describe("calendarQueries keys and staleTime (ui.md → List loading mode)", () => {
    it("every query key nests under the feature root", () => {
        const all = [
            calendarQueries.list({}),
            calendarQueries.detail(ID),
            calendarQueries.entries(ID, { from: "2027-01-01", to: "2027-12-31" }),
            calendarQueries.assignments(ID),
            calendarQueries.changes({ scope: "mine" }),
            calendarQueries.change(ID),
            calendarQueries.sourceStatus(),
            calendarQueries.sourceRuns(),
            calendarQueries.sourceDays(2027),
        ];
        for (const options of all) expect(options.queryKey[0]).toBe(CALENDAR_KEY[0]);
    });

    it("/calendar is paged and keeps its params in the key with staleTime 30 s", () => {
        const first = calendarQueries.list({ page: 1, take: 20 });
        const second = calendarQueries.list({ page: 2, take: 20 });
        expect(first.queryKey).not.toEqual(second.queryKey);
        expect(first.staleTime).toBe(STALE);
    });

    it("/calendar/changes is paged and the scope splits the key, with staleTime 30 s", () => {
        const waiting = calendarQueries.changes({ scope: "waiting_me", page: 1, take: 25 });
        const mine = calendarQueries.changes({ scope: "mine", page: 1, take: 25 });
        expect(waiting.queryKey).not.toEqual(mine.queryKey);
        expect(waiting.staleTime).toBe(STALE);
    });

    it("day table, locations, steps, runs, and source days are full reads with staleTime 30 s", () => {
        expect(calendarQueries.entries(ID, { from: "2027-01-01", to: "2027-12-31" }).staleTime).toBe(STALE);
        expect(calendarQueries.assignments(ID).staleTime).toBe(STALE);
        expect(calendarQueries.change(ID).staleTime).toBe(STALE);
        expect(calendarQueries.sourceRuns().staleTime).toBe(STALE);
        expect(calendarQueries.sourceDays(2027).staleTime).toBe(STALE);
    });

    it("the entries key splits on include_cancelled (C-AC16)", () => {
        const range = { from: "2027-01-01", to: "2027-12-31" };
        expect(calendarQueries.entries(ID, range).queryKey).not.toEqual(calendarQueries.entries(ID, { ...range, include_cancelled: true }).queryKey);
    });
});

const run = (status: ResponseCalendarSourceRunDTO["status"]): ResponseCalendarSourceRunDTO => ({
    id: ID, kind: "API", trigger: "MANUAL", status, started_at: "2027-01-04T03:00:00Z", finished_at: null,
    rows_fetched: 0, requests_created: 0, skipped_overrides: 0, skipped_past: 0, error_code: null,
});

describe("nextSourceRunPoll (C-AC51: the manual run polls until the run ends)", () => {
    it.each(["QUEUED", "RUNNING"] as const)("keeps polling while the newest run is %s", (status) => {
        expect(nextSourceRunPoll({ items: [run(status), run("SUCCEEDED")] })).toBe(SOURCE_RUN_POLL_MS);
    });

    it.each(["SUCCEEDED", "FAILED", "SKIPPED"] as const)("stops polling when the runs are %s", (status) => {
        expect(nextSourceRunPoll({ items: [run(status)] })).toBe(false);
    });

    it("does not poll before the first answer or with no run", () => {
        expect(nextSourceRunPoll(undefined)).toBe(false);
        expect(nextSourceRunPoll({ items: [] })).toBe(false);
    });

    it("the source runs query uses it as its refetchInterval", () => {
        const options = calendarQueries.sourceRuns();
        const interval = options.refetchInterval as (query: { state: { data?: { items: ResponseCalendarSourceRunDTO[] } } }) => number | false;
        expect(interval({ state: { data: { items: [run("RUNNING")] } } })).toBe(SOURCE_RUN_POLL_MS);
        expect(interval({ state: { data: { items: [run("SUCCEEDED")] } } })).toBe(false);
    });
});
