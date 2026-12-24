/** @vitest-environment jsdom */
// T36, AC39 (UI), AC40, AC60 (BR22, BR26): the page "Jadwal Saya" of the employee shell.
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({
    result: { data: undefined, isLoading: false, isError: false, refetch: vi.fn() } as Record<string, unknown>,
}));
vi.mock("@/features/schedule/use.schedule", () => ({ useMySchedule: () => state.result }));
vi.mock("@/components/employee-shell/use-pwa-install", () => ({ usePwaInstall: () => ({ mode: "manual", install: vi.fn(), close: vi.fn() }) }));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
// The announcement card moved to Beranda (schedule BR64). A pending row here proves that this page does not show it.
vi.mock("@/features/me/announcement/use.announcement", () => ({
    useRequiredAnnouncements: () => ({ data: { items: [{ id: "a-1", title: "Aturan jam masuk gudang", due_date: null, overdue: false }], next_cursor: null }, isLoading: false, isError: false }),
}));

import { MySchedulePage } from "@/features/schedule/components/my-schedule-page";
import { dayOf, emptyDayOf } from "./my-schedule.fixtures";

const week = {
    from: "2026-03-08",
    days: [
        dayOf({ work_date: "2026-03-08" }),
        dayOf({ work_date: "2026-03-09", status: "DAY_OFF", local_start: null, local_end: null, break_minutes: null }, [
            { work_date: "2026-03-09", calendar_entry_id: "c1", day_type_name: "Libur Nasional", effect: "OFF", work_from: null, work_until: null },
        ]),
        emptyDayOf("2026-03-10", "NO_SCHEDULE_MATCH", "NO_ASSIGNMENT"),
    ],
};

afterEach(() => {
    cleanup();
    state.result = { data: undefined, isLoading: false, isError: false, refetch: vi.fn() };
});

describe("AC128: the work place on the day card (BR47)", () => {
    it("shows the Tempat Kerja badge and the Area WFA name of a WFA day", () => {
        state.result = { ...state.result, data: { ...week, days: [dayOf({ work_mode: "WFA", work_mode_source: "ROSTER_ENTRY", wfa_area: { id: "55555555-5555-4555-8555-555555555555", name: "Dekat Office 1" } })] } };
        render(<MySchedulePage />);

        const place = within(screen.getByTestId("work-place"));
        expect(place.getByText("WFA")).toBeTruthy();
        expect(place.getByText("Dekat Office 1")).toBeTruthy();
    });

    it("shows WFO without an area, and shows no work place when none is planned", () => {
        state.result = { ...state.result, data: { ...week, days: [dayOf({ work_mode: "WFO", work_mode_source: "ARRANGEMENT" }), dayOf({ work_date: "2026-03-10" })] } };
        render(<MySchedulePage />);

        const [first, second] = screen.getAllByTestId("schedule-day-card");
        expect(within(first!).getByText("WFO")).toBeTruthy();
        expect(within(second!).queryByTestId("work-place")).toBeNull();
    });
});

describe("AC39: day cards of Jadwal Saya", () => {
    it("shows today first with the time, the zone label, and the break", () => {
        state.result = { ...state.result, data: week };
        render(<MySchedulePage />);
        const cards = screen.getAllByTestId("schedule-day-card");
        expect(cards).toHaveLength(3);
        const today = within(cards[0]!);
        expect(today.getByText("Hari ini, Minggu 8 Mar")).toBeTruthy();
        expect(today.getByText("Terjadwal")).toBeTruthy();
        expect(today.getByText(/10\.00 - 19\.00 WIB/)).toBeTruthy();
        expect(today.getByText(/Istirahat 60 menit/)).toBeTruthy();
    });

    it("labels a day off with its calendar day type, and shows no time", () => {
        state.result = { ...state.result, data: week };
        render(<MySchedulePage />);
        const off = within(screen.getAllByTestId("schedule-day-card")[1]!);
        expect(off.getByText("Libur")).toBeTruthy();
        expect(off.getByText("Libur Nasional · Libur")).toBeTruthy();
        expect(off.queryByText(/WIB/)).toBeNull();
    });

    it("labels every no-plan status as Belum ada jadwal", () => {
        state.result = {
            ...state.result,
            data: {
                from: "2026-03-08",
                days: [
                    emptyDayOf("2026-03-08", "NO_SCHEDULE_MATCH", "NO_ROSTER_ENTRY"),
                    emptyDayOf("2026-03-09", "SCHEDULE_AMBIGUOUS"),
                    emptyDayOf("2026-03-10", "SUBSTITUTE_UNDEFINED"),
                ],
            },
        };
        render(<MySchedulePage />);
        expect(screen.getAllByText("Belum ada jadwal")).toHaveLength(3);
    });

    it("never shows a roster status: a draft or submitted roster has no label (BR22)", () => {
        state.result = { ...state.result, data: { from: "2026-03-08", days: [{ ...dayOf({ work_date: "2026-03-08" }), roster_status: "SUBMITTED" }] } };
        render(<MySchedulePage />);
        expect(screen.queryByText(/SUBMITTED|DRAFT|Diajukan|Draf/i)).toBeNull();
    });
});

describe("AC40: states of Jadwal Saya", () => {
    it("shows the message for an account without an employee (empty days)", () => {
        state.result = { ...state.result, data: { from: "2026-03-08", days: [] } };
        render(<MySchedulePage />);
        expect(screen.getByText("Akun ini belum terhubung dengan data karyawan.")).toBeTruthy();
        expect(screen.queryByTestId("schedule-day-card")).toBeNull();
    });

    it("shows skeleton cards while loading", () => {
        state.result = { ...state.result, isLoading: true };
        render(<MySchedulePage />);
        expect(screen.getByTestId("my-schedule-skeleton")).toBeTruthy();
    });

    it("shows an inline retry on error", () => {
        const refetch = vi.fn();
        state.result = { ...state.result, isError: true, refetch };
        render(<MySchedulePage />);
        fireEvent.click(screen.getByRole("button", { name: "Coba lagi" }));
        expect(refetch).toHaveBeenCalledTimes(1);
    });
});

describe("AC60: the page is a read-only own-row list", () => {
    it("has no write control", () => {
        state.result = { ...state.result, data: week };
        render(<MySchedulePage />);
        expect(screen.queryAllByRole("button")).toHaveLength(0);
    });

    it("shows no announcement card and no install card: both are on Beranda (BR63, BR64)", () => {
        state.result = { ...state.result, data: week };
        render(<MySchedulePage />);
        expect(screen.queryByText("Aturan jam masuk gudang")).toBeNull();
        expect(screen.queryByTestId("employee-card-slot")).toBeNull();
        expect(screen.queryByTestId("install-card")).toBeNull();
    });
});
