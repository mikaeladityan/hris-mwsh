/** @vitest-environment jsdom */
// T32, AC4, AC56: the assignment list `/schedule/assignments` (schedule/ui.md → Penetapan Pola). The real component, columns,
// `DataTable`, and the end and cancel dialogs; fakes only for the data hooks, the router link, the menu, the filter row,
// the side panel, the calendar, and the page title.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseScheduleAssignmentDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    table: { search: "", setSearch: vi.fn(), queryParams: { page: 1, take: 25 } as Record<string, unknown>, page: 1, take: 25, setPage: vi.fn() },
    query: { items: [] as unknown[], total: 0, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    end: { mutateAsync: vi.fn(), isPending: false },
    cancel: { mutateAsync: vi.fn(), isPending: false },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/schedule/schedule.queries", () => ({ SCHEDULE_LIST_TAKE: 25 }));
vi.mock("@/features/schedule/use.schedule", () => ({
    useScheduleAssignmentTableState: () => mocks.table,
    useScheduleAssignmentQuery: () => mocks.query,
}));
vi.mock("@/features/schedule/use.schedule-form", () => ({ useActionScheduleAssignment: () => ({ end: mocks.end, cancel: mocks.cancel }) }));
vi.mock("@/features/schedule/components/assignment-list-filters", () => ({ AssignmentListFilters: () => null }));
// The panel has its own test. The double shows only whether the list opened it.
vi.mock("@/features/schedule/components/assignment-panel", () => ({
    AssignmentPanel: ({ open }: { open: boolean }) => (open ? createElement("div", { "data-testid": "assignment-panel" }) : null),
}));
// The Radix menu needs a layout engine. The double renders every item at once and keeps the item actions.
vi.mock("@/components/ui/dropdown-menu", () => ({
    DropdownMenu: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuTrigger: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuContent: ({ children }: { children: ReactNode }) => createElement("div", null, children),
    DropdownMenuSeparator: () => null,
    DropdownMenuItem: ({ children, onSelect }: { children: ReactNode; onSelect?: () => void }) =>
        createElement("button", { type: "button", onClick: onSelect }, children),
}));
// The calendar popover needs a layout engine. The double keeps the value wiring.
vi.mock("@/components/ui/form/date-picker", () => ({
    DatePickerField: ({ value, onChange, "aria-label": label }: { value?: string; onChange: (date: string) => void; "aria-label"?: string }) =>
        createElement("input", { "aria-label": label, value: value ?? "", onChange: (event: { target: { value: string } }) => onChange(event.target.value) }),
}));

import { AssignmentList } from "@/features/schedule/components/assignment-list";

const row = (over: Partial<ResponseScheduleAssignmentDTO> = {}): ResponseScheduleAssignmentDTO => ({
    id: "asg-1",
    pattern: { id: "pat-1", name: "Pola Toko", pattern_type: "FIXED" },
    company: { id: "co-1", name: "PT Maju" },
    target_level: "LOCATION",
    target: { id: "loc-1", name: "Toko Pusat" },
    valid_from: "2027-02-01",
    valid_until: null,
    status: "ACTIVE",
    cancelled_at: null,
    cancel_reason: null,
    created_at: "2026-12-23T03:00:00Z",
    ...over,
});

function renderList(permissions: string[] = [PERMISSIONS.schedule.read, PERMISSIONS.schedule.manage]) {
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
    return render(
        <JotaiProvider store={store}>
            <AssignmentList />
        </JotaiProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.table, { search: "", page: 1, take: 25, queryParams: { page: 1, take: 25 } });
    Object.assign(mocks.query, { items: [row()], total: 1, isLoading: false, isFetching: false, isError: false });
    Object.assign(mocks.end, { isPending: false });
    Object.assign(mocks.cancel, { isPending: false });
    mocks.end.mutateAsync.mockResolvedValue({});
    mocks.cancel.mutateAsync.mockResolvedValue({});
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AC4: the assignment rows", () => {
    it("has one h1 and shows the pattern, the level, the target, the dates, and the status", () => {
        renderList();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Penetapan Pola"]);
        const line = within(screen.getByRole("row", { name: /Toko Pusat/ }));
        expect(line.getByText("Pola Toko")).toBeTruthy();
        expect(line.getByText("Lokasi")).toBeTruthy();
        expect(line.getByText("Toko Pusat")).toBeTruthy();
        expect(line.getByText("01/02/2027")).toBeTruthy();
        expect(line.getByText("Tanpa batas")).toBeTruthy();
        expect(line.getByText("Berlaku")).toBeTruthy();
    });

    it("puts the pattern first and links it to its detail", () => {
        renderList();
        expect(screen.getAllByRole("columnheader")[0]?.textContent?.trim()).toBe("Pola");
        expect(screen.getByRole("link", { name: "Pola Toko" }).getAttribute("href")).toBe("/schedule/patterns/pat-1");
    });

    it("shows the end date of a closed row and one label per status", () => {
        mocks.query.items = [
            row({ id: "a", target: { id: "t1", name: "Target A" }, status: "UPCOMING" }),
            row({ id: "b", target: { id: "t2", name: "Target B" }, status: "ENDED", valid_until: "2027-06-01" }),
            row({ id: "c", target: { id: "t3", name: "Target C" }, status: "CANCELLED" }),
        ];
        renderList();
        expect(within(screen.getByRole("row", { name: /Target A/ })).getByText("Akan Berlaku")).toBeTruthy();
        const ended = within(screen.getByRole("row", { name: /Target B/ }));
        expect(ended.getByText("Berakhir")).toBeTruthy();
        expect(ended.getByText("01/06/2027")).toBeTruthy();
        expect(within(screen.getByRole("row", { name: /Target C/ })).getByText("Dibatalkan")).toBeTruthy();
    });

    it("names the level of every row from the label map", () => {
        mocks.query.items = [
            row({ id: "a", target_level: "EMPLOYEE", target: { id: "t1", name: "Budi" } }),
            row({ id: "b", target_level: "EMPLOYEE_TYPE", target: { id: "t2", name: "Tetap" } }),
        ];
        renderList();
        expect(within(screen.getByRole("row", { name: /Budi/ })).getByText("Karyawan")).toBeTruthy();
        expect(within(screen.getByRole("row", { name: /Tipe Karyawan/ })).getByText("Tipe Karyawan")).toBeTruthy();
    });
});

describe("AC56: the row menu follows the status", () => {
    const menuOf = (name: RegExp) => within(screen.getByRole("row", { name }));

    it("offers Akhiri alone for a live row", () => {
        renderList();
        const line = menuOf(/Toko Pusat/);
        expect(line.getByRole("button", { name: "Akhiri" })).toBeTruthy();
        expect(line.queryByRole("button", { name: "Batalkan" })).toBeNull();
    });

    it("offers Akhiri and Batalkan for an upcoming row", () => {
        mocks.query.items = [row({ status: "UPCOMING" })];
        renderList();
        const line = menuOf(/Toko Pusat/);
        expect(line.getByRole("button", { name: "Akhiri" })).toBeTruthy();
        expect(line.getByRole("button", { name: "Batalkan" })).toBeTruthy();
    });

    it("offers no menu for an ended or a cancelled row", () => {
        mocks.query.items = [row({ id: "b", status: "ENDED", valid_until: "2027-06-01" }), row({ id: "c", status: "CANCELLED", target: { id: "t3", name: "Target C" } })];
        renderList();
        expect(screen.queryByRole("button", { name: /Aksi penetapan/ })).toBeNull();
        expect(screen.queryByRole("button", { name: "Akhiri" })).toBeNull();
    });

    it("hides the menu and Tambah Penetapan from an account with schedule:read only", () => {
        renderList([PERMISSIONS.schedule.read]);
        expect(screen.queryByRole("button", { name: /Aksi penetapan/ })).toBeNull();
        expect(screen.queryByRole("button", { name: /Tambah Penetapan/ })).toBeNull();
    });
});

describe("AC56: end an assignment", () => {
    it("needs a date, then ends the row and closes the dialog", async () => {
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Akhiri" }));
        const dialog = within(screen.getByRole("dialog"));
        const confirm = dialog.getByRole("button", { name: "Akhiri" }) as HTMLButtonElement;
        expect(confirm.disabled).toBe(true);
        fireEvent.change(dialog.getByLabelText("Berlaku Sampai"), { target: { value: "2027-06-01" } });
        expect(confirm.disabled).toBe(false);
        fireEvent.click(confirm);
        await waitFor(() => expect(mocks.end.mutateAsync).toHaveBeenCalledWith({ id: "asg-1", valid_until: "2027-06-01" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("keeps the dialog open when the API refuses, and the hook shows the message", async () => {
        mocks.end.mutateAsync.mockRejectedValue(new ApiClientError(422, "Tanggal akhir sudah berjalan.", undefined));
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Akhiri" }));
        const dialog = within(screen.getByRole("dialog"));
        fireEvent.change(dialog.getByLabelText("Berlaku Sampai"), { target: { value: "2027-01-01" } });
        fireEvent.click(dialog.getByRole("button", { name: "Akhiri" }));
        await waitFor(() => expect(mocks.end.mutateAsync).toHaveBeenCalledTimes(1));
        expect(screen.getByRole("dialog")).toBeTruthy();
    });
});

describe("AC56: cancel an assignment", () => {
    const openDialog = () => {
        fireEvent.click(screen.getByRole("button", { name: "Batalkan" }));
        return within(screen.getByRole("dialog"));
    };

    it("needs a reason, then cancels the row and closes the dialog", async () => {
        mocks.query.items = [row({ status: "UPCOMING" })];
        renderList();
        const dialog = openDialog();
        const confirm = dialog.getByRole("button", { name: "Batalkan Penetapan" }) as HTMLButtonElement;
        expect(confirm.disabled).toBe(true);
        fireEvent.change(dialog.getByLabelText("Alasan"), { target: { value: "Salah target" } });
        expect(confirm.disabled).toBe(false);
        fireEvent.click(confirm);
        await waitFor(() => expect(mocks.cancel.mutateAsync).toHaveBeenCalledWith({ id: "asg-1", reason: "Salah target" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("keeps the dialog open when the API refuses, and closes with Batal without a call", async () => {
        mocks.query.items = [row({ status: "UPCOMING" })];
        mocks.cancel.mutateAsync.mockRejectedValue(new ApiClientError(422, "Penetapan sudah berjalan, tidak bisa dibatalkan.", undefined));
        renderList();
        const dialog = openDialog();
        fireEvent.change(dialog.getByLabelText("Alasan"), { target: { value: "Salah target" } });
        fireEvent.click(dialog.getByRole("button", { name: "Batalkan Penetapan" }));
        await waitFor(() => expect(mocks.cancel.mutateAsync).toHaveBeenCalledTimes(1));
        expect(screen.getByRole("dialog")).toBeTruthy();
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batal" }));
        expect(mocks.cancel.mutateAsync).toHaveBeenCalledTimes(1);
    });
});

describe("Tambah Penetapan opens the side panel", () => {
    it("shows the primary action beside the title and opens the panel on click", () => {
        renderList();
        expect(screen.queryByTestId("assignment-panel")).toBeNull();
        fireEvent.click(screen.getByRole("button", { name: /Tambah Penetapan/ }));
        expect(screen.getByTestId("assignment-panel")).toBeTruthy();
    });
});

describe("states of the assignment list (FU04)", () => {
    it("shows skeleton cells while loading, and no data row or empty text", () => {
        Object.assign(mocks.query, { items: [], isLoading: true });
        const { container } = renderList();
        expect(container.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Belum ada penetapan.")).toBeNull();
    });

    it("shows the empty text with a create action for a manager", () => {
        Object.assign(mocks.query, { items: [], total: 0 });
        renderList();
        expect(screen.getByText("Belum ada penetapan.")).toBeTruthy();
        expect(screen.getAllByRole("button", { name: /Tambah Penetapan/ })).toHaveLength(2);
    });

    it("shows the filter empty text when a filter is set", () => {
        Object.assign(mocks.table, { queryParams: { page: 1, take: 25, status: "ENDED" } });
        Object.assign(mocks.query, { items: [], total: 0 });
        renderList();
        expect(screen.getByText("Tidak ada hasil untuk filter ini.")).toBeTruthy();
    });

    it("shows a retry on error", () => {
        Object.assign(mocks.query, { items: [], isError: true });
        renderList();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
    });
});
