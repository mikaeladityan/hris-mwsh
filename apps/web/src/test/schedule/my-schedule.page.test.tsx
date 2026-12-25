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
    vi.unstubAllGlobals();
    state.result = { data: undefined, isLoading: false, isError: false, refetch: vi.fn() };
});

describe("AC128: the work place on the day card (BR47)", () => {
    it("shows the Tempat Kerja badge and the Area WFA name of a WFA day", () => {
        state.result = { ...state.result, data: { ...week, days: [dayOf({ work_mode: "WFA", work_mode_source: "ROSTER_ENTRY", wfa_area: { id: "55555555-5555-4555-8555-555555555555", name: "Dekat Office 1" } })] } };
        render(<MySchedulePage />);

        expect(within(screen.getByTestId("work-place")).getByText("WFA")).toBeTruthy();
        expect(within(screen.getByTestId("schedule-day-card")).getByText("Istirahat 60 menit, Dekat Office 1")).toBeTruthy();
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
        expect(today.getByText("Terjadwal").className).toContain("sr-only");
        expect(today.getByTestId("work-hours").textContent).toMatch(/10:00 . 19:00 WIB/);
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

describe("AC165: the look of the employee app", () => {
    const show = (days: unknown[]) => {
        state.result = { ...state.result, data: { from: "2026-03-08", days } };
        render(<MySchedulePage />);
        return screen.getAllByTestId("schedule-day-card");
    };

    it("puts today on the dark panel and the other days on cards", () => {
        const cards = show(week.days);
        expect(cards.map((card) => card.className.includes("bg-hero"))).toEqual([true, false, false]);
    });

    it("shows every period of a split day, with its break and its area", () => {
        const at = (no: number, local_start: string, local_end: string, over = {}) => ({ ...dayOf({ local_start, local_end, break_minutes: 0, work_mode: "WFO", ...over }).planned, occurrence_no: no });
        const periods = [at(1, "00:05:00", "03:00:00"), at(2, "09:00:00", "11:00:00", { break_minutes: 30, work_mode: "WFA", wfa_area: { id: "55555555-5555-4555-8555-555555555555", name: "Dekat Office 1" } })];
        const [card] = show([{ ...dayOf(), planned: periods[0], occurrences: periods }]);
        const inside = within(card!);
        expect(inside.getByTestId("work-hours").textContent).toMatch(/00:05 . 11:00 WIB/);
        expect(inside.getByText("2 periode")).toBeTruthy();
        expect(inside.getAllByTestId("schedule-period").map((row) => row.textContent)).toEqual([
            expect.stringMatching(/Periode 1.*00:05 . 03:00/),
            expect.stringMatching(/Periode 2.*09:00 . 11:00.*Istirahat 30 menit, Dekat Office 1/),
        ]);
        expect(inside.getByText("WFO")).toBeTruthy();
        expect(inside.getByText("WFA")).toBeTruthy();
    });

    it("has a strip of the first seven days; a tap moves the focus to the card of that day", () => {
        const days = Array.from({ length: 14 }, (_, i) => (i === 1 ? emptyDayOf("2026-03-09", "DAY_OFF") : dayOf({ work_date: `2026-03-${String(8 + i).padStart(2, "0")}` })));
        const scrollIntoView = vi.fn();
        vi.stubGlobal("matchMedia", () => ({ matches: false }));
        Element.prototype.scrollIntoView = scrollIntoView;
        const cards = show(days);
        const strip = within(screen.getByRole("group", { name: "Pilih tanggal" })).getAllByRole("button");
        expect(strip.map((button) => button.getAttribute("aria-label"))).toEqual([
            "Hari ini, Minggu 8 Mar, Terjadwal", "Senin 9 Mar, Libur", "Selasa 10 Mar, Terjadwal", "Rabu 11 Mar, Terjadwal", "Kamis 12 Mar, Terjadwal", "Jumat 13 Mar, Terjadwal", "Sabtu 14 Mar, Terjadwal",
        ]);
        expect(strip.map((button) => button.getAttribute("aria-current"))).toEqual(["date", null, null, null, null, null, null]);
        fireEvent.click(strip[2]!);
        expect(scrollIntoView).toHaveBeenCalledTimes(1);
        expect(document.activeElement).toBe(cards[2]);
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
        // The date strip only moves the view.
        const strip = screen.getByRole("group", { name: "Pilih tanggal" });
        expect(screen.queryAllByRole("button").filter((button) => !strip.contains(button))).toHaveLength(0);
    });

    it("shows no announcement card and no install card: both are on Beranda (BR63, BR64)", () => {
        state.result = { ...state.result, data: week };
        render(<MySchedulePage />);
        expect(screen.queryByText("Aturan jam masuk gudang")).toBeNull();
        expect(screen.queryByTestId("employee-card-slot")).toBeNull();
        expect(screen.queryByTestId("install-card")).toBeNull();
    });
});
