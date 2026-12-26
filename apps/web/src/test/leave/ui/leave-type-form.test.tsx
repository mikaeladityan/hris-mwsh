/** @vitest-environment jsdom */
// AC14, AC15, BR11, BR12: the leave type page (leave ui.md → Leave types). The real form, schema, and submit flow; fakes only for
// the data and write hooks, the router, and the page title. Radix selects need a layout engine, so a select keeps its default.
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { cloneElement, createElement, isValidElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseLeaveTypeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => {
    const write = () => ({
        submit: vi.fn(),
        resend: vi.fn(),
        settle: vi.fn(() => true),
        periksaData: vi.fn(),
        uncertain: false,
        lockedByOther: false,
        isSaving: false,
    });
    return { create: write(), update: write(), navigate: vi.fn(), detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() } };
});

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    useNavigate: () => mocks.navigate,
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/leave/use.leave", () => ({
    useLeaveTypeCreateSlot: () => ({}),
    useFormLeaveTypeCreate: () => mocks.create,
    useLeaveTypeUpdateSlot: () => ({}),
    useFormLeaveTypeUpdate: () => mocks.update,
    useLeaveType: () => mocks.detail,
}));

import { LeaveTypeCreate, LeaveTypeEdit } from "@/features/leave/components/leave-type-form";

// The Radix checkbox measures its hidden form input. jsdom has no ResizeObserver.
globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const TYPE_ID = "11111111-1111-4111-8111-111111111111";
const TYPE:ResponseLeaveTypeDTO = {
    id: TYPE_ID,
    code: "cuti_haid",
    name: "Cuti Haid",
    sort_order: 20,
    active: true,
    deducts: "NONE",
    paid: true,
    document_rule: "NEVER",
    count_basis: "WORK_DAYS",
    allows_half_day: false,
    excuses_attendance: true,
    eligible_gender: "FEMALE",
    current_limits: { max_days_per_request: 14, backdate_limit_work_days: 3, attachment_from_day: 2 },
};

const MANAGER = [PERMISSIONS.masterData.manage, PERMISSIONS.company.accessAll];

function renderPage(page: ReactNode, permissions: string[] = MANAGER) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "manager",
        permissions,
        is_system: false,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const view = render(<JotaiProvider store={store}>{page}</JotaiProvider>);
    // A cloned element, so React renders again after a change of the mocked query.
    return { again: () => view.rerender(<JotaiProvider store={store}>{isValidElement(page) ? cloneElement(page) : page}</JotaiProvider>) };
}
const field = (label: string) => screen.getByLabelText(new RegExp(`^${label}`));
const type = (label: string, value: string) => fireEvent.change(field(label), { target: { value } });

beforeEach(() => {
    for (const write of [mocks.create, mocks.update]) {
        write.submit.mockResolvedValue({ sent: true, response: TYPE });
        Object.assign(write, { uncertain: false, lockedByOther: false, isSaving: false });
    }
    Object.assign(mocks.detail, { data: TYPE, isLoading: false, isError: false });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("LeaveTypeForm: create", () => {
    it("refuses an empty code and name at their fields and sends nothing", async () => {
        renderPage(<LeaveTypeCreate />);
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Kode wajib diisi")).toBeTruthy();
        expect(screen.getByText("Nama wajib diisi")).toBeTruthy();
        expect(mocks.create.submit).not.toHaveBeenCalled();
    });

    it("sends the create command without the key and leaves the page after the save", async () => {
        renderPage(<LeaveTypeCreate />);
        type("Kode", "izin_lain");
        type("Nama", "Izin Lain");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.create.submit).toHaveBeenCalledTimes(1));
        expect(mocks.create.submit).toHaveBeenCalledWith({
            code: "izin_lain",
            name: "Izin Lain",
            deducts: "ANNUAL",
            paid: true,
            document_rule: "NEVER",
            count_basis: "WORK_DAYS",
            allows_half_day: false,
            excuses_attendance: true,
        });
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/master-data/jenis-cuti", search: { page: 1 } }));
    });

    it("shows a 409 duplicate code at the `code` field", async () => {
        mocks.create.submit.mockRejectedValue(new ApiClientError(409, "Kode jenis cuti sudah dipakai", { error: { code: "TYPE_CODE_TAKEN" } }));
        renderPage(<LeaveTypeCreate />);
        type("Kode", "izin_lain");
        type("Nama", "Izin Lain");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        const message = await screen.findByText("Kode jenis cuti sudah dipakai");
        // The message belongs to the `Kode` field (ui.md → Forms), never to `Nama` (tofe-r1-s40-F1).
        expect((field("Kode").getAttribute("aria-describedby") ?? "").split(" ")).toContain(message.id);
        expect(field("Kode").getAttribute("aria-invalid")).toBe("true");
        expect((field("Nama").getAttribute("aria-describedby") ?? "").split(" ")).not.toContain(message.id);
        expect(field("Nama").getAttribute("aria-invalid")).not.toBe("true");
        expect(screen.getAllByText("Kode jenis cuti sudah dipakai")).toHaveLength(1);
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("locks the fields and shows `Kirim Ulang` while the outcome is uncertain", () => {
        mocks.create.uncertain = true;
        renderPage(<LeaveTypeCreate />);
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        // A disabled fieldset disables its fields; the property of the input alone does not show it.
        expect(field("Kode").matches(":disabled")).toBe(true);
    });
});

describe("LeaveTypeForm: edit", () => {
    it("fills the form, keeps the code read only, and shows the current numbers read only", () => {
        renderPage(<LeaveTypeEdit id={TYPE_ID} />);
        expect((field("Nama") as HTMLInputElement).value).toBe("Cuti Haid");
        expect((field("Kode") as HTMLInputElement).value).toBe("cuti_haid");
        expect((field("Kode") as HTMLInputElement).disabled).toBe(true);
        expect(screen.getByText("14 hari")).toBeTruthy();
    });

    it("sends only the changed field and never the code (BR12)", async () => {
        renderPage(<LeaveTypeEdit id={TYPE_ID} />);
        type("Nama", "Cuti Haid Baru");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.update.submit).toHaveBeenCalledTimes(1));
        expect(mocks.update.submit).toHaveBeenCalledWith({ id: TYPE_ID, body: { name: "Cuti Haid Baru" } });
    });

    it("sends only the field the user edited after a reload brought another change (tofe-r1-s7-F1)", async () => {
        const { again } = renderPage(<LeaveTypeEdit id={TYPE_ID} />);
        type("Nama", "Cuti Haid Baru");
        mocks.detail.data = { ...TYPE, paid: false };
        again();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.update.submit).toHaveBeenCalledTimes(1));
        expect(mocks.update.submit).toHaveBeenCalledWith({ id: TYPE_ID, body: { name: "Cuti Haid Baru" } });
    });

    it("keeps the form and the edits when a reload fails, with `Coba Lagi` (tofe-r1-s7-F2)", () => {
        const { again } = renderPage(<LeaveTypeEdit id={TYPE_ID} />);
        type("Nama", "Cuti Haid Baru");
        Object.assign(mocks.detail, { isError: true });
        again();
        expect((field("Nama") as HTMLInputElement).value).toBe("Cuti Haid Baru");
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(mocks.detail.refetch).toHaveBeenCalledTimes(1);
    });

    it("links to Pengaturan only for a user with `settings:read` (tofe-r1-s7-F3)", () => {
        renderPage(<LeaveTypeEdit id={TYPE_ID} />, [...MANAGER, PERMISSIONS.settings.read]);
        expect(screen.getByRole("link", { name: "Atur di Pengaturan" }).getAttribute("href")).toBe("/system-settings/parameters");
        cleanup();
        renderPage(<LeaveTypeEdit id={TYPE_ID} />);
        expect(screen.queryByRole("link", { name: "Atur di Pengaturan" })).toBeNull();
    });

    it("keeps `Simpan` disabled while nothing changed", () => {
        renderPage(<LeaveTypeEdit id={TYPE_ID} />);
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("shows no `Simpan` and locks the fields without all-company access", () => {
        renderPage(<LeaveTypeEdit id={TYPE_ID} />, [PERMISSIONS.masterData.manage]);
        expect(screen.queryByRole("button", { name: "Simpan" })).toBeNull();
        expect(field("Nama").matches(":disabled")).toBe(true);
    });

    it("shows `Coba Lagi` when the type does not load", () => {
        Object.assign(mocks.detail, { data: undefined, isError: true });
        renderPage(<LeaveTypeEdit id={TYPE_ID} />);
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });
});
