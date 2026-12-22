/** @vitest-environment jsdom */
// T68, AC122 (BR55): the count badge of the sidebar item "Jadwal Mingguan". The real sync component, query factory, atom, and the
// sidebar helper; a fake for the list service only.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, waitFor } from "@testing-library/react";
import { Provider, createStore } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { SIDEBAR_GROUPS } from "@/components/layout/sidebar.config";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { RosterBadgeSync } from "@/features/schedule/components/roster-badge-sync";
import { rosterBadgeAtom, rosterBadgeOf, withRosterBadge } from "@/features/schedule/roster-badge";

const mocks = vi.hoisted(() => ({ listRosters: vi.fn() }));
vi.mock("@/features/schedule/schedule.service", () => ({ listRosters: mocks.listRosters }));

const user = (permissions: string[]): AuthUser => ({ id: "1", email: "a@example.com", status: "ACTIVE", role: "staff", permissions, profile: { first_name: "A", last_name: null, photo: null } });

function mount(permissions: string[]) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
        <QueryClientProvider client={client}>
            <Provider store={store}>
                <RosterBadgeSync />
            </Provider>
        </QueryClientProvider>,
    );
    return store;
}

beforeEach(() => {
    mocks.listRosters.mockImplementation(async (query: { status: string }) => ({ items: [], total: query.status === "SUBMITTED" ? 3 : 2 }));
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC122: the badge count", () => {
    it("counts the rows that wait for approval for the approve key", async () => {
        const store = mount(["schedule:read", "schedule:roster:approve"]);

        await waitFor(() => expect(store.get(rosterBadgeAtom)).toEqual({ count: 3, status: "SUBMITTED" }));
        expect(mocks.listRosters).toHaveBeenCalledTimes(1);
        expect(mocks.listRosters).toHaveBeenCalledWith({ status: "SUBMITTED", page: 1, take: 1 });
    });

    it("counts the rows ready to lock for the lock key", async () => {
        const store = mount(["schedule:read", "schedule:roster:lock"]);

        await waitFor(() => expect(store.get(rosterBadgeAtom)).toEqual({ count: 2, status: "APPROVED" }));
    });

    it("adds both for an account with both keys", async () => {
        const store = mount(["schedule:read", "schedule:roster:approve", "schedule:roster:lock"]);

        await waitFor(() => expect(store.get(rosterBadgeAtom).count).toBe(5));
        expect(store.get(rosterBadgeAtom).status).toBeUndefined();
    });

    it("sends no request for an account with neither key or without schedule:read", () => {
        const plain = mount(["schedule:read"]);
        expect(plain.get(rosterBadgeAtom)).toEqual({ count: 0 });
        cleanup();
        mount(["schedule:roster:approve"]);

        expect(mocks.listRosters).not.toHaveBeenCalled();
    });
});

describe("the badge on the item", () => {
    const groupsOf = () => SIDEBAR_GROUPS.filter((group) => group.label === "Jadwal Kerja");
    const rosterItem = (groups: ReturnType<typeof groupsOf>) => groups[0]?.items.find((item) => item.url === "/schedule/rosters/entry");

    it("sets the count and a link that opens on the counted status", () => {
        const item = rosterItem(withRosterBadge(groupsOf(), rosterBadgeOf({ approve: 4, lock: null })));

        expect(item?.badge).toBe(4);
        expect(item?.badgeSearch).toEqual({ status: "SUBMITTED" });
    });

    it("opens on Semua when both counts add up, and leaves the item alone for a count of 0", () => {
        expect(rosterItem(withRosterBadge(groupsOf(), rosterBadgeOf({ approve: 1, lock: 1 })))?.badgeSearch).toEqual({ status: "ALL" });
        expect(rosterItem(withRosterBadge(groupsOf(), { count: 0 }))?.badge).toBeUndefined();
    });
});
