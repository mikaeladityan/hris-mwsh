/** @vitest-environment jsdom */
// T31, AC1, AC3, AC32, AC33, AC54, AC55: the pattern detail `/schedule/patterns/$id` (schedule/ui.md → Detail pola).
// The real component, tables, and dialog; fakes only for the data hooks, the router link, the menu, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";
import { patternOf, shiftOf, versionOf } from "./pattern.fixtures";

const mocks = vi.hoisted(() => ({
    query: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    setActive: { mutate: vi.fn(), isPending: false },
    cancel: { mutateAsync: vi.fn(), isPending: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: Record<string, string>; children: ReactNode }) =>
        createElement("a", { href: Object.entries(params ?? {}).reduce((path, [key, value]) => path.replace(`$${key}`, value), to) }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
// The Radix menu needs a layout engine. The double renders every item at once and keeps the item actions.
vi.mock("@/components/ui/dropdown-menu", () => ({
    DropdownMenu: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuTrigger: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuContent: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuItem: ({ children, onSelect, asChild, disabled }: { children: ReactNode; onSelect?: () => void; asChild?: boolean; disabled?: boolean }) =>
        asChild ? createElement("div", null, children) : createElement("button", { type: "button", disabled, onClick: onSelect }, children),
}));
vi.mock("@/features/schedule/use.schedule", () => ({ useSchedulePattern: () => mocks.query }));
vi.mock("@/features/schedule/use.schedule-form", () => ({
    useActionSchedulePattern: () => ({ setActive: mocks.setActive }),
    useActionScheduleVersion: () => ({ cancel: mocks.cancel }),
}));

import { PatternDetail } from "@/features/schedule/components/pattern-detail";
import { ApiClientError } from "@/lib/api-error";

const UPCOMING = versionOf({ id: "55555555-5555-4555-8555-555555555555", version_no: 2, valid_from: "2027-03-01", status: "UPCOMING", row_version: 1 });
const ENDED = versionOf({ id: "66666666-6666-4666-8666-666666666666", version_no: 0, status: "ENDED", valid_from: "2026-01-05", valid_until: "2027-01-04" });

function renderDetail(permissions: string[] = [PERMISSIONS.schedule.read, PERMISSIONS.schedule.manage]) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    render(
        <JotaiProvider store={store}>
            <PatternDetail id="11111111-1111-4111-8111-111111111111" />
        </JotaiProvider>,
    );
    return store;
}

beforeEach(() => {
    Object.assign(mocks.query, { data: patternOf({ versions: [UPCOMING, versionOf()] }), isLoading: false, isError: false });
    Object.assign(mocks.setActive, { isPending: false });
    Object.assign(mocks.cancel, { isPending: false });
    mocks.cancel.mutateAsync.mockResolvedValue({});
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC1: the header, the facts, and the local times", () => {
    it("shows the name, the status, the company, the type, and the current and next version start", () => {
        renderDetail();
        expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Pola Kerja: Pola Kerja");
        expect(screen.getByText("Aktif")).toBeTruthy();
        expect(screen.getByText("PT Maju")).toBeTruthy();
        expect(screen.getByText("Tetap")).toBeTruthy();
        const facts = within(screen.getByText("Versi Berlaku").closest("div")!);
        expect(facts.getByText("04/01/2027")).toBeTruthy();
        expect(within(screen.getByText("Versi Berikutnya").closest("div")!).getByText("01/03/2027")).toBeTruthy();
    });

    it("shows the days of the current version with Monday 09.00 - 17.30 and a paid break of 45 minutes", () => {
        renderDetail();
        const monday = within(screen.getByTestId("version-day-1"));
        expect(monday.getByText("09.00 - 17.30")).toBeTruthy();
        expect(monday.getByText("45 menit, berbayar")).toBeTruthy();
        expect(within(screen.getByTestId("version-day-6")).getByText("Libur")).toBeTruthy();
    });

    it("selecting a version row shows its own days", () => {
        mocks.query.data = patternOf({ versions: [UPCOMING, versionOf(), { ...ENDED, days: versionOf().days.map((day) => (day.weekday === 2 ? { ...day, end_time: "16:00" } : day)) }] });
        renderDetail();
        expect(within(screen.getByTestId("version-day-2")).getByText("09.00 - 17.00")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Lihat versi 0" }));
        expect(within(screen.getByTestId("version-day-2")).getByText("09.00 - 16.00")).toBeTruthy();
    });
});

describe("AC3: a shift pattern shows its shifts", () => {
    it("lists shift III and shift N with the next-day mark", () => {
        mocks.query.data = patternOf({
            pattern_type: "SHIFT",
            versions: [
                versionOf({
                    days: [],
                    shifts: [shiftOf(), shiftOf({ id: "77777777-7777-4777-8777-777777777777", code: "N", name: "Shift Malam", start_time: "22:00", end_time: "06:00", ends_next_day: true })],
                }),
            ],
        });
        renderDetail();
        expect(within(screen.getByTestId("version-shift-III")).getByText("13.00 - 22.00")).toBeTruthy();
        expect(within(screen.getByTestId("version-shift-N")).getByText("22.00 - 06.00 (hari berikutnya)")).toBeTruthy();
    });
});

describe("AC32, AC33: the version table and its actions", () => {
    it("labels each version from its state", () => {
        renderDetail();
        expect(within(screen.getByTestId("version-row-2")).getByText("Akan Berlaku")).toBeTruthy();
        expect(within(screen.getByTestId("version-row-1")).getByText("Berlaku")).toBeTruthy();
    });

    it("shows Tambah Versi and the version menu to a manager, for the unbegun version only", () => {
        renderDetail();
        expect(screen.getByRole("link", { name: /Tambah Versi/ }).getAttribute("href")).toBe("/schedule/patterns/11111111-1111-4111-8111-111111111111/versions/new");
        expect(screen.getByRole("link", { name: "Ubah Versi" }).getAttribute("href")).toBe(
            "/schedule/patterns/11111111-1111-4111-8111-111111111111/versions/55555555-5555-4555-8555-555555555555/edit",
        );
        expect(within(screen.getByTestId("version-row-1")).queryByRole("button", { name: /Aksi versi/ })).toBeNull();
        expect(within(screen.getByTestId("version-row-2")).getByRole("button", { name: "Aksi versi 2" })).toBeTruthy();
    });

    it("hides every write action from a user with schedule:read only", () => {
        renderDetail([PERMISSIONS.schedule.read]);
        expect(screen.queryByRole("link", { name: /Tambah Versi/ })).toBeNull();
        expect(screen.queryByRole("button", { name: /Aksi versi/ })).toBeNull();
        expect(screen.queryByRole("button", { name: "Nonaktifkan" })).toBeNull();
    });

    it("turns the pattern off from the Lainnya menu", () => {
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Nonaktifkan" }));
        expect(mocks.setActive.mutate).toHaveBeenCalledWith({ id: "11111111-1111-4111-8111-111111111111", active: false });
    });
});

describe("AC54, AC55: cancel a version", () => {
    const openDialog = () => {
        fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));
        return within(screen.getByRole("dialog"));
    };

    it("needs a reason, then cancels the version and closes the dialog (AC54)", async () => {
        renderDetail();
        const dialog = openDialog();
        const confirm = dialog.getByRole("button", { name: "Batalkan Versi" }) as HTMLButtonElement;
        expect(confirm.disabled).toBe(true);
        fireEvent.change(dialog.getByLabelText("Alasan"), { target: { value: "Salah tanggal" } });
        expect(confirm.disabled).toBe(false);
        fireEvent.click(confirm);
        await waitFor(() => expect(mocks.cancel.mutateAsync).toHaveBeenCalledWith({ versionId: UPCOMING.id, reason: "Salah tanggal" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("keeps the dialog open when the API refuses, and the hook shows the message (AC55)", async () => {
        mocks.cancel.mutateAsync.mockRejectedValue(new ApiClientError(422, "Versi sudah berjalan, tidak bisa dibatalkan.", { code: "VERSION_BEGUN" }));
        renderDetail();
        const dialog = openDialog();
        fireEvent.change(dialog.getByLabelText("Alasan"), { target: { value: "Salah tanggal" } });
        fireEvent.click(dialog.getByRole("button", { name: "Batalkan Versi" }));
        await waitFor(() => expect(mocks.cancel.mutateAsync).toHaveBeenCalledTimes(1));
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("closes with Batal and sends nothing", () => {
        renderDetail();
        const dialog = openDialog();
        fireEvent.click(dialog.getByRole("button", { name: "Batal" }));
        expect(mocks.cancel.mutateAsync).not.toHaveBeenCalled();
    });
});

describe("states of the detail (FU04)", () => {
    it("shows a skeleton while loading", () => {
        Object.assign(mocks.query, { data: undefined, isLoading: true });
        renderDetail();
        expect(screen.getByTestId("pattern-detail-skeleton")).toBeTruthy();
    });

    it("shows a retry on error", () => {
        Object.assign(mocks.query, { data: undefined, isError: true });
        renderDetail();
        fireEvent.click(screen.getByRole("button", { name: "Coba lagi" }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });
});
