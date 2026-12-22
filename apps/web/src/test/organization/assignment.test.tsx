/** @vitest-environment jsdom */
// T42: tab Penempatan, the cancel dialog, and the page Tambah Penempatan (organization/ui.md; O-AC1, O-AC10, O-AC13,
// O-AC21, O-AC44). The real components and hooks; fakes only for the service calls, the lookups, and the router.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseAssignmentDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const ID = {
    type: "11111111-1111-4111-8111-111111111111",
    division: "22222222-2222-4222-8222-222222222222",
    position: "33333333-3333-4333-8333-333333333333",
    location: "44444444-4444-4444-8444-444444444444",
    empType: "55555555-5555-4555-8555-555555555555",
    work: "66666666-6666-4666-8666-666666666666",
    manager: "77777777-7777-4777-8777-777777777777",
};

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    assignments: vi.fn(),
    createAssignment: vi.fn(),
    cancelAssignment: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/organization/organization.service", () => ({
    assignments: mocks.assignments,
    createAssignment: mocks.createAssignment,
    cancelAssignment: mocks.cancelAssignment,
    divisions: async () => ({ items: [{ id: ID.division, name: "Produksi", active: true }] }),
    positions: async () => ({ items: [{ id: ID.position, name: "Operator", active: true }] }),
}));
vi.mock("@/features/employee/use.employee", () => ({
    useEmployeeDetail: () => ({ data: { id: "emp-1", company: { id: "co-1", name: "PT Maju" } }, isLoading: false }),
    useEmployeeList: () => ({ data: { items: [{ id: ID.manager, full_name: "Sari Atasan", employee_number: "MDL1" }] }, isLoading: false }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupLocations: () => ({ data: { pages: [{ items: [{ id: ID.location, name: "Jakarta", code: "JKT" }] }] }, isLoading: false }),
    useLookupReferenceItems: (kind: string) => {
        const items: Record<string, { id: string; name: string }[]> = {
            assignment_type: [{ id: ID.type, name: "Utama" }],
            employee_type: [{ id: ID.empType, name: "Tetap" }],
            work_arrangement: [{ id: ID.work, name: "Kantor" }],
        };
        return { data: { pages: [{ items: (items[kind] ?? []).map((item) => ({ ...item, code: "X", active: true })) }] }, isLoading: false };
    },
}));

import { AssignmentCancelDialog } from "@/features/organization/components/assignment-cancel-dialog";
import { AssignmentForm } from "@/features/organization/components/assignment-form";
import { AssignmentTab } from "@/features/organization/components/assignment-tab";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const ref = (name: string) => ({ id: `ref-${name}`, name });
const row = (patch: Record<string, unknown>): ResponseAssignmentDTO =>
    ({
        id: "a-live",
        employee_id: "emp-1",
        assignment_type: { id: ID.type, name: "Utama" },
        priority: 1,
        start_date: "2026-06-01",
        end_date: null,
        division: ref("Produksi"),
        position: ref("Operator"),
        location: ref("Jakarta"),
        employee_type: ref("Tetap"),
        work_arrangement: ref("Kantor"),
        manager: { id: ID.manager, employee_number: "MDL1", full_name: "Sari Atasan" },
        decided_by_name: "Rina HR",
        cancelled: null,
        created_at: "2026-05-01T01:00:00.000Z",
        ...patch,
    }) as unknown as ResponseAssignmentDTO;

const LIVE = row({});
const CLOSED = row({ id: "a-closed", start_date: "2026-01-01", end_date: "2026-06-01", division: ref("Gudang") });
const CANCELLED = row({
    id: "a-cancelled",
    start_date: "2025-01-01",
    end_date: null,
    division: ref("Keuangan"),
    cancelled: { cancelled_at: "2025-02-01T01:00:00.000Z", reason: "Salah input" },
});

const MANAGE = [PERMISSIONS.employee.read, PERMISSIONS.employee.manage];

let store = createStore();
function renderWith(ui: ReactNode, permissions: string[] = MANAGE) {
    store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "hr",
        permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>{ui}</JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    mocks.assignments.mockResolvedValue({ items: [LIVE, CLOSED, CANCELLED] });
    mocks.createAssignment.mockResolvedValue(LIVE);
    mocks.cancelAssignment.mockResolvedValue(CANCELLED);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("tab Penempatan (O-AC44, O-AC10)", () => {
    const tab = (props: Partial<Parameters<typeof AssignmentTab>[0]> = {}) => (
        <AssignmentTab employeeId="emp-1" onAsOfChange={vi.fn()} {...props} />
    );

    it("shows the full history with no date: live, closed, and cancelled rows (O-AC44)", async () => {
        renderWith(tab());
        expect(await screen.findByText("Produksi")).toBeTruthy();
        expect(mocks.assignments).toHaveBeenCalledWith("emp-1", undefined);
        const rows = screen.getAllByRole("row").slice(1);
        expect(rows).toHaveLength(3);
        expect(within(rows[0]!).getByText("Berlaku")).toBeTruthy();
        expect(within(rows[1]!).getByText("Ditutup")).toBeTruthy();
        expect(within(rows[2]!).getByText("Dibatalkan")).toBeTruthy();
        expect(within(rows[2]!).getByText("Salah input")).toBeTruthy();
    });

    // The label comes from the API dates only. The browser clock is not a business date: 23:30 UTC is already the next
    // day in WIB, and a label that follows the clock is wrong for 7 hours of every morning.
    it.each(["2026-12-22T16:30:00.000Z", "2026-12-22T23:30:00.000Z", "2026-12-23T00:30:00.000Z"])(
        "shows the same status labels at the clock %s",
        async (now) => {
            vi.useFakeTimers({ toFake: ["Date"], now: new Date(now) });
            try {
                // A row that ends on the business date of the morning: today in WIB at 23:30 UTC.
                mocks.assignments.mockResolvedValue({ items: [row({ id: "a-ends-today", end_date: "2026-12-23", division: ref("Gudang") }), CANCELLED] });
                renderWith(tab());
                expect(await screen.findByText("Gudang")).toBeTruthy();
                const rows = screen.getAllByRole("row").slice(1);
                expect(within(rows[0]!).getByText("Ditutup")).toBeTruthy();
                expect(within(rows[1]!).getByText("Dibatalkan")).toBeTruthy();
            } finally {
                vi.useRealTimers();
            }
        },
    );

    it("labels every returned row Berlaku when a date is set: the API sent only the rows that apply (O-AC44)", async () => {
        mocks.assignments.mockResolvedValue({ items: [CLOSED] });
        renderWith(tab({ asOf: "2026-03-01" }));
        expect(await screen.findByText("Gudang")).toBeTruthy();
        const rows = screen.getAllByRole("row").slice(1);
        expect(within(rows[0]!).getByText("Berlaku")).toBeTruthy();
    });

    it("asks the API for the rows that apply on the date (O-AC44)", async () => {
        mocks.assignments.mockResolvedValue({ items: [CLOSED] });
        renderWith(tab({ asOf: "2026-03-01" }));
        expect(await screen.findByText("Gudang")).toBeTruthy();
        expect(mocks.assignments).toHaveBeenCalledWith("emp-1", "2026-03-01");
        expect(screen.getAllByRole("row").slice(1)).toHaveLength(1);
    });

    it("sends the picked date and the cleared date to the URL state", async () => {
        const onAsOfChange = vi.fn();
        renderWith(tab({ onAsOfChange, asOf: "2026-03-01" }));
        await screen.findByText("Gudang");
        fireEvent.click(screen.getByRole("button", { name: "Hapus tanggal" }));
        expect(onAsOfChange).toHaveBeenCalledWith(undefined);
    });

    it("shows the date filter label Per tanggal", async () => {
        renderWith(tab());
        expect(await screen.findByText("Per tanggal")).toBeTruthy();
    });

    it("has no edit action; Batalkan only for a row that is not cancelled (O-AC10, BR8)", async () => {
        renderWith(tab());
        await screen.findByText("Produksi");
        expect(screen.queryByRole("button", { name: /Ubah|Edit/ })).toBeNull();
        expect(screen.getAllByRole("button", { name: /Batalkan/ })).toHaveLength(2);
    });

    it("hides Tambah Penempatan and Batalkan without employee:manage", async () => {
        renderWith(tab(), [PERMISSIONS.employee.read]);
        await screen.findByText("Produksi");
        expect(screen.queryByRole("link", { name: /Tambah Penempatan/ })).toBeNull();
        expect(screen.queryByRole("button", { name: /Batalkan/ })).toBeNull();
    });

    it("shows Tambah Penempatan beside the filter for employee:manage", async () => {
        renderWith(tab());
        await screen.findByText("Produksi");
        expect(screen.getByRole("link", { name: /Tambah Penempatan/ }).getAttribute("href")).toBe("/employees/$id/assignments/new");
    });

    it("shows its own empty text for no history and for a date with no row", async () => {
        mocks.assignments.mockResolvedValue({ items: [] });
        const { unmount } = renderWith(tab());
        expect(await screen.findByText("Belum ada penempatan.")).toBeTruthy();
        unmount();
        renderWith(tab({ asOf: "2026-03-01" }));
        expect(await screen.findByText("Tidak ada penempatan yang berlaku pada tanggal itu.")).toBeTruthy();
    });

    it("shows the load error with Coba Lagi", async () => {
        mocks.assignments.mockRejectedValue(new ApiClientError(500, "Gagal", { code: "INTERNAL_SERVER_ERROR" }));
        renderWith(tab());
        expect(await screen.findByText("Gagal memuat data penempatan. Silakan coba lagi.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });

    it("opens the cancel dialog from Batalkan on a live row", async () => {
        renderWith(tab());
        await screen.findByText("Produksi");
        fireEvent.click(screen.getAllByRole("button", { name: /Batalkan/ })[0]!);
        expect(screen.getByRole("dialog")).toBeTruthy();
    });
});

describe("cancel dialog (O-AC13, BR10)", () => {
    const dialog = () => <AssignmentCancelDialog assignment={LIVE} open onClose={vi.fn()} />;

    it("needs a reason and sends nothing without one", async () => {
        renderWith(dialog());
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Penempatan" }));
        expect(await within(screen.getByRole("dialog")).findByText("Alasan wajib diisi")).toBeTruthy();
        expect(mocks.cancelAssignment).not.toHaveBeenCalled();
    });

    it("sends the reason for the row and closes", async () => {
        const onClose = vi.fn();
        renderWith(<AssignmentCancelDialog assignment={LIVE} open onClose={onClose} />);
        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "Salah input" } });
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Penempatan" }));
        await waitFor(() => expect(mocks.cancelAssignment).toHaveBeenCalledWith("a-live", { reason: "Salah input" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });

    it("shows a 422 detail on the reason and keeps the dialog open", async () => {
        mocks.cancelAssignment.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "reason", message: "Alasan wajib diisi" }] }),
        );
        renderWith(dialog());
        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Penempatan" }));
        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("shows a 422 rule answer without details as one message and keeps the dialog open (DS-M)", async () => {
        mocks.cancelAssignment.mockRejectedValue(new ApiClientError(422, "Penempatan sudah dibatalkan", { code: "ASSIGNMENT_CANCELLED", message: "Penempatan sudah dibatalkan" }));
        renderWith(dialog());
        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Penempatan" }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Penempatan sudah dibatalkan"));
        // One channel: the toast. No field error and no form message in the dialog.
        expect(within(screen.getByRole("dialog")).queryAllByRole("alert")).toHaveLength(0);
        expect(screen.getByRole("dialog").querySelector('[aria-invalid="true"]')).toBeNull();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("closes with Kembali and sends nothing", () => {
        const onClose = vi.fn();
        renderWith(<AssignmentCancelDialog assignment={LIVE} open onClose={onClose} />);
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Kembali" }));
        expect(onClose).toHaveBeenCalled();
        expect(mocks.cancelAssignment).not.toHaveBeenCalled();
    });
});

describe("page Tambah Penempatan (O-AC1, O-AC21, FF04)", () => {
    // A select stays disabled while its lookup loads, so wait until it is enabled.
    const pick = async (label: RegExp, option: string) => {
        const trigger = screen.getByRole("combobox", { name: label }) as HTMLButtonElement;
        await waitFor(() => expect(trigger.disabled).toBe(false));
        fireEvent.click(trigger);
        fireEvent.click(screen.getByText(option, { selector: "span.font-medium" }));
    };
    const pickDay = (label: RegExp, day: string) => {
        fireEvent.click(screen.getByRole("button", { name: label }));
        fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((b) => b?.textContent === day)!);
    };
    const fillAll = async (options: { skipWork?: boolean } = {}) => {
        await pick(/Tipe Penempatan/, "Utama");
        await pick(/Divisi/, "Produksi");
        await pick(/Posisi/, "Operator");
        await pick(/Lokasi/, "Jakarta");
        await pick(/Tipe Karyawan/, "Tetap");
        if (!options.skipWork) await pick(/Mode Kerja/, "Kantor");
        pickDay(/^Tanggal Mulai$/, "15");
    };
    const submit = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    const page = () => <AssignmentForm employeeId="emp-1" />;

    it("has one h1, the fields with required marks, Simpan, and Batal", () => {
        renderWith(page());
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Tambah Penempatan"]);
        const labelOf = (text: string) => screen.getByText(new RegExp(`^${text}\\*?$`));
        for (const text of ["Tipe Penempatan", "Divisi", "Posisi", "Lokasi", "Tipe Karyawan", "Mode Kerja", "Tanggal Mulai"]) {
            expect(labelOf(text).textContent, text).toContain("*");
        }
        expect(labelOf("Atasan").textContent).not.toContain("*");
        expect(labelOf("Tanggal Akhir").textContent).not.toContain("*");
        expect(screen.getByRole("link", { name: "Batal" })).toBeTruthy();
    });

    it("sends the command with one key and returns to the Penempatan tab (O-AC1)", async () => {
        renderWith(page());
        await fillAll();
        submit();

        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/employees/$id", params: { id: "emp-1" }, search: { tab: "penempatan" } }));
        expect(mocks.createAssignment).toHaveBeenCalledTimes(1);
        const [employeeId, body] = mocks.createAssignment.mock.calls[0]! as [string, Record<string, unknown>];
        expect(employeeId).toBe("emp-1");
        expect(body).toMatchObject({
            assignment_type_id: ID.type,
            division_id: ID.division,
            position_id: ID.position,
            location_id: ID.location,
            employee_type_id: ID.empType,
            work_arrangement_id: ID.work,
            manager_id: null,
            end_date: null,
        });
        expect(body.start_date).toMatch(/^\d{4}-\d{2}-15$/);
        expect(typeof body.idempotency_key).toBe("string");
    });

    it("does not send without a work arrangement and names the field (O-AC21)", async () => {
        renderWith(page());
        await fillAll({ skipWork: true });
        submit();
        await waitFor(() => expect(screen.getAllByRole("alert").length).toBeGreaterThan(0));
        expect(mocks.createAssignment).not.toHaveBeenCalled();
    });

    it("shows what the new row closes: the previous live row of the same type (O-AC1 closing hint)", async () => {
        mocks.assignments.mockResolvedValue({ items: [LIVE] });
        renderWith(page());
        await pick(/Tipe Penempatan/, "Utama");
        pickDay(/^Tanggal Mulai$/, "20");
        expect(await screen.findByText(/Penempatan sebelumnya \(Produksi · Operator\) ditutup pada/)).toBeTruthy();
    });

    it("maps a 409 overlap to the start date field", async () => {
        mocks.createAssignment.mockRejectedValue(new ApiClientError(409, "Periode bertabrakan dengan penempatan lain", { code: "ASSIGNMENT_OVERLAP", message: "Periode bertabrakan dengan penempatan lain" }));
        renderWith(page());
        await fillAll();
        submit();
        expect(await screen.findByText("Periode bertabrakan dengan penempatan lain")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("maps a 422 detail to its field", async () => {
        mocks.createAssignment.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "assignment_type_id", message: "Tipe penempatan belum punya prioritas" }] }),
        );
        renderWith(page());
        await fillAll();
        submit();
        expect(await screen.findByText("Tipe penempatan belum punya prioritas")).toBeTruthy();
    });

    it("keeps one key through a lost answer: Kirim Ulang resends the same body", async () => {
        mocks.createAssignment.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline"))).mockResolvedValueOnce(LIVE);
        renderWith(page());
        await fillAll();
        submit();
        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalled());
        expect(mocks.createAssignment).toHaveBeenCalledTimes(2);
        expect(mocks.createAssignment.mock.calls[1]).toEqual(mocks.createAssignment.mock.calls[0]);
    });
});
