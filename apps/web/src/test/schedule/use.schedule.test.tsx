/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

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

import { currentUserAtom } from "@/features/auth/auth.store";
import * as scheduleService from "@/features/schedule/schedule.service";
import {
    useMySchedule,
    useScheduleAssignments,
    useScheduleEmployeeLookup,
    useSchedulePattern,
    useSchedulePatterns,
    useScheduleRoster,
    useScheduleRosterCandidates,
    useScheduleRosters,
} from "@/features/schedule/use.schedule";
import { PERMISSIONS } from "@/shared/permissions";

const ID = "11111111-1111-4111-8111-111111111111";
const page = { items: [], total: 0, page: 1, take: 25, query: {} };

function makeWrapper(permissions: string[], signedIn = true) {
    const store = createStore();
    if (signedIn) {
        store.set(currentUserAtom, {
            id: "actor",
            email: "hr@example.test",
            status: "ACTIVE",
            role: "hr",
            permissions,
            is_system: false,
            profile: { first_name: "HR", last_name: null, photo: null },
        });
    }
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
        <Provider store={store}>
            <QueryClientProvider client={qc}>{children}</QueryClientProvider>
        </Provider>
    );
    return { wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("READ hooks wait for their permission key (FD10, L073; the API RequirePerm decides)", () => {
    it("lists load with schedule:read and call the service with the params (AC49)", async () => {
        vi.mocked(scheduleService.listPatterns).mockResolvedValue(page as never);
        vi.mocked(scheduleService.listAssignments).mockResolvedValue(page as never);
        vi.mocked(scheduleService.listRosters).mockResolvedValue(page as never);
        const { wrapper } = makeWrapper([PERMISSIONS.schedule.read]);
        const patterns = renderHook(() => useSchedulePatterns({ page: 1, take: 25 }), { wrapper });
        const assignments = renderHook(() => useScheduleAssignments({ page: 1 }), { wrapper });
        const rosters = renderHook(() => useScheduleRosters({ page: 2 }), { wrapper });
        await waitFor(() => expect(patterns.result.current.data).toEqual(page));
        await waitFor(() => expect(assignments.result.current.data).toEqual(page));
        await waitFor(() => expect(rosters.result.current.data).toEqual(page));
        expect(vi.mocked(scheduleService.listPatterns).mock.calls).toEqual([[{ page: 1, take: 25 }]]);
        expect(vi.mocked(scheduleService.listAssignments).mock.calls).toEqual([[{ page: 1 }]]);
        expect(vi.mocked(scheduleService.listRosters).mock.calls).toEqual([[{ page: 2 }]]);
    });

    it("lists never fetch without schedule:read", () => {
        const { wrapper } = makeWrapper([PERMISSIONS.schedule.rosterManage]);
        renderHook(() => useSchedulePatterns({}), { wrapper });
        renderHook(() => useScheduleAssignments({}), { wrapper });
        renderHook(() => useScheduleRosters({}), { wrapper });
        expect(scheduleService.listPatterns).not.toHaveBeenCalled();
        expect(scheduleService.listAssignments).not.toHaveBeenCalled();
        expect(scheduleService.listRosters).not.toHaveBeenCalled();
    });

    it("detail reads wait for an id and for schedule:read", async () => {
        vi.mocked(scheduleService.patternDetail).mockResolvedValue({ id: ID } as never);
        vi.mocked(scheduleService.rosterDetail).mockResolvedValue({ id: ID } as never);
        const { wrapper } = makeWrapper([PERMISSIONS.schedule.read]);
        renderHook(() => useSchedulePattern(undefined), { wrapper });
        renderHook(() => useScheduleRoster(undefined), { wrapper });
        expect(scheduleService.patternDetail).not.toHaveBeenCalled();
        expect(scheduleService.rosterDetail).not.toHaveBeenCalled();

        const pattern = renderHook(() => useSchedulePattern(ID), { wrapper });
        const roster = renderHook(() => useScheduleRoster(ID, { revision: 2 }), { wrapper });
        await waitFor(() => expect(pattern.result.current.data).toEqual({ id: ID }));
        await waitFor(() => expect(roster.result.current.data).toEqual({ id: ID }));
        expect(vi.mocked(scheduleService.rosterDetail).mock.calls).toEqual([[ID, { revision: 2 }]]);

        const denied = makeWrapper([]);
        renderHook(() => useSchedulePattern(ID), { wrapper: denied.wrapper });
        expect(vi.mocked(scheduleService.patternDetail).mock.calls).toHaveLength(1);
    });

    it("the employee lookup needs schedule:manage", async () => {
        vi.mocked(scheduleService.lookupEmployees).mockResolvedValue({ items: [] } as never);
        const reader = makeWrapper([PERMISSIONS.schedule.read]);
        renderHook(() => useScheduleEmployeeLookup({} as never), { wrapper: reader.wrapper });
        expect(scheduleService.lookupEmployees).not.toHaveBeenCalled();

        const manager = makeWrapper([PERMISSIONS.schedule.manage]);
        const { result } = renderHook(() => useScheduleEmployeeLookup({} as never), { wrapper: manager.wrapper });
        await waitFor(() => expect(result.current.data).toEqual({ items: [] }));
    });

    it("the employee lookup stays idle while `enabled` is false", () => {
        const { wrapper } = makeWrapper([PERMISSIONS.schedule.manage]);
        renderHook(() => useScheduleEmployeeLookup({} as never, false), { wrapper });
        expect(scheduleService.lookupEmployees).not.toHaveBeenCalled();
    });

    it("the roster candidates need schedule:roster:manage and an id", async () => {
        vi.mocked(scheduleService.rosterCandidates).mockResolvedValue({ items: [] } as never);
        const reader = makeWrapper([PERMISSIONS.schedule.read]);
        renderHook(() => useScheduleRosterCandidates(ID), { wrapper: reader.wrapper });
        expect(scheduleService.rosterCandidates).not.toHaveBeenCalled();

        const manager = makeWrapper([PERMISSIONS.schedule.rosterManage]);
        renderHook(() => useScheduleRosterCandidates(undefined), { wrapper: manager.wrapper });
        expect(scheduleService.rosterCandidates).not.toHaveBeenCalled();
        const { result } = renderHook(() => useScheduleRosterCandidates(ID), { wrapper: manager.wrapper });
        await waitFor(() => expect(result.current.data).toEqual({ items: [] }));
    });
});

describe("useMySchedule is self-service (S01 exception; AC58)", () => {
    it("loads for a signed-in account with no permission key", async () => {
        vi.mocked(scheduleService.mySchedule).mockResolvedValue({ from: "2026-01-01", days: [] } as never);
        const { wrapper } = makeWrapper([]);
        const { result } = renderHook(() => useMySchedule({ from: "2026-01-01" }), { wrapper });
        await waitFor(() => expect(result.current.data).toEqual({ from: "2026-01-01", days: [] }));
        expect(vi.mocked(scheduleService.mySchedule).mock.calls).toEqual([[{ from: "2026-01-01" }]]);
    });

    it("never fetches before the account loads", () => {
        const { wrapper } = makeWrapper([], false);
        renderHook(() => useMySchedule(), { wrapper });
        expect(scheduleService.mySchedule).not.toHaveBeenCalled();
    });
});
