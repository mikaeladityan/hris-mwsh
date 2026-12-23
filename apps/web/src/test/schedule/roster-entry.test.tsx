/** @vitest-environment jsdom */
// T68, BR55, AC122 (entry): the menu item "Jadwal Mingguan" opens the grid of the next period of the own location for a holder of
// `schedule:roster:manage` with a primary placement; every other case opens the list. The real entry component and date rule; fakes for
// the lookup, the permissions, and the router `Navigate`.
import { cleanup, render, screen } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const LOCATION = "33333333-3333-4333-8333-333333333333";

const mocks = vi.hoisted(() => ({
    perms: new Set<string>(),
    lookup: { data: undefined as unknown, isLoading: false, isError: false },
    navigated: [] as { to: string; search: unknown }[],
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Navigate: ({ to, search }: { to: string; search: unknown }) => {
        mocks.navigated.push({ to, search });
        return createElement("span", { "data-testid": "navigated" }, to);
    },
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/auth/use.permissions", () => ({ usePermissions: () => ({ has: (key: string) => mocks.perms.has(key) }) }));
vi.mock("@/features/schedule/use.schedule", () => ({ useScheduleOwnLocation: () => mocks.lookup }));

import { RosterEntry } from "@/features/schedule/components/roster-entry";
import { nextPeriodStart } from "@/features/schedule/roster-entry.logic";

const lookup = (over: { earliest_valid_from?: string | null; own_location_id?: string | null; own_location_name?: string | null } = {}) => ({
    earliest_valid_from: "2027-03-08",
    own_location_id: LOCATION,
    own_location_name: "Office 1",
    ...over,
});

beforeEach(() => {
    mocks.perms = new Set(["schedule:read", "schedule:roster:manage"]);
    mocks.lookup = { data: lookup(), isLoading: false, isError: false };
    mocks.navigated = [];
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("the next period of the own location", () => {
    it("is the Monday on or after the earliest valid date: today is the day before it", () => {
        // Monday 2027-03-08 is the day after Sunday 2027-03-07: the next week starts tomorrow.
        expect(nextPeriodStart("2027-03-08")).toBe("2027-03-08");
        // Wednesday 2027-03-10 is the day after Tuesday: the next week starts on Monday 2027-03-15.
        expect(nextPeriodStart("2027-03-10")).toBe("2027-03-15");
        expect(nextPeriodStart("2027-03-09")).toBe("2027-03-15");
    });
});

describe("BR55: the entry of the menu item", () => {
    it("opens the grid of the next week of the own location for the manage key with a placement", () => {
        render(<RosterEntry search={{ page: 1 }} />);

        expect(mocks.navigated).toEqual([{ to: "/schedule/rosters/week", search: { location_id: LOCATION, period_start: "2027-03-08" } }]);
    });

    it("opens the list when the account has no primary placement (the location is null)", () => {
        mocks.lookup = { data: lookup({ own_location_id: null, own_location_name: null }), isLoading: false, isError: false };

        render(<RosterEntry search={{ page: 1 }} />);

        expect(mocks.navigated).toEqual([{ to: "/schedule/rosters", search: { page: 1 } }]);
    });

    it("opens the list when no date is known", () => {
        mocks.lookup = { data: lookup({ earliest_valid_from: null }), isLoading: false, isError: false };

        render(<RosterEntry search={{ page: 1 }} />);

        expect(mocks.navigated[0]?.to).toBe("/schedule/rosters");
    });

    it("opens the list for an account without the manage key, and does not wait for the lookup", () => {
        mocks.perms = new Set(["schedule:read", "schedule:roster:approve"]);
        mocks.lookup = { data: undefined, isLoading: true, isError: false };

        render(<RosterEntry search={{ page: 1 }} />);

        expect(mocks.navigated).toEqual([{ to: "/schedule/rosters", search: { page: 1 } }]);
    });

    it("keeps the status of a badge link and opens the list on it", () => {
        render(<RosterEntry search={{ page: 1, status: "SUBMITTED" }} />);

        expect(mocks.navigated).toEqual([{ to: "/schedule/rosters", search: { page: 1, status: "SUBMITTED" } }]);
    });

    it("waits with a skeleton while the lookup loads, and opens the list when it fails", () => {
        mocks.lookup = { data: undefined, isLoading: true, isError: false };
        const first = render(<RosterEntry search={{ page: 1 }} />);
        expect(mocks.navigated).toEqual([]);
        expect(screen.queryByTestId("navigated")).toBeNull();
        first.unmount();

        mocks.lookup = { data: undefined, isLoading: false, isError: true };
        render(<RosterEntry search={{ page: 1 }} />);
        expect(mocks.navigated[0]?.to).toBe("/schedule/rosters");
    });
});
