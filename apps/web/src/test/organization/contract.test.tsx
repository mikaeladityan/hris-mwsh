/** @vitest-environment jsdom */
// T43: tab Kontrak, the side panel Tambah Kontrak, and the cancel dialog (organization/ui.md; O-AC13, O-AC24, O-AC26,
// O-AC27, O-AC28). The real components and hooks; fakes only for the service calls and the router.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { addMonthsLastDay } from "@/features/organization/contract-dates";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseContractDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const ID = {
    fixed: "11111111-1111-4111-8111-111111111111",
    permanent: "22222222-2222-4222-8222-222222222222",
    old: "33333333-3333-4333-8333-333333333333",
};

const mocks = vi.hoisted(() => ({
    contracts: vi.fn(),
    contractTypes: vi.fn(),
    createContract: vi.fn(),
    cancelContract: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/features/organization/organization.service", () => ({
    contracts: mocks.contracts,
    contractTypes: mocks.contractTypes,
    createContract: mocks.createContract,
    cancelContract: mocks.cancelContract,
}));

import { ContractCancelDialog } from "@/features/organization/components/contract-cancel-dialog";
import { ContractPanel } from "@/features/organization/components/contract-panel";
import { ContractTab } from "@/features/organization/components/contract-tab";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const TYPES = [
    { id: ID.fixed, name: "PKWT 12 bulan", category: "FIXED_TERM", default_months: 12, active: true },
    { id: ID.permanent, name: "PKWTT", category: "PERMANENT", default_months: null, active: true },
    { id: ID.old, name: "Kontrak Lama", category: "FIXED_TERM", default_months: 6, active: false },
];

const row = (patch: Record<string, unknown>): ResponseContractDTO =>
    ({
        id: "c-live",
        employee_id: "emp-1",
        contract_type: { id: ID.fixed, name: "PKWT 12 bulan" },
        category: "FIXED_TERM",
        contract_number: "K-001",
        start_date: "2026-01-01",
        last_day: "2026-12-31",
        cancelled: null,
        created_at: "2026-01-01T01:00:00.000Z",
        ...patch,
    }) as unknown as ResponseContractDTO;

const LIVE = row({});
const PERMANENT = row({ id: "c-perm", contract_type: { id: ID.permanent, name: "PKWTT" }, category: "PERMANENT", contract_number: "K-002", start_date: "2027-01-01", last_day: null });
const CANCELLED = row({ id: "c-cancelled", contract_number: "K-000", cancelled: { cancelled_at: "2025-02-01T01:00:00.000Z", reason: "Salah input" } });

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
    mocks.contracts.mockResolvedValue({ items: [LIVE, PERMANENT, CANCELLED] });
    mocks.contractTypes.mockResolvedValue({ items: TYPES });
    mocks.createContract.mockResolvedValue(LIVE);
    mocks.cancelContract.mockResolvedValue(CANCELLED);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("end date of a contract type with N months (O-AC26, BR18)", () => {
    it("is the start date plus N months minus one day", () => {
        expect(addMonthsLastDay("2026-01-15", 12)).toBe("2027-01-14");
        expect(addMonthsLastDay("2026-01-01", 12)).toBe("2026-12-31");
        expect(addMonthsLastDay("2026-03-10", 6)).toBe("2026-09-09");
    });

    it("keeps the month end when the target month is shorter", () => {
        // 31 Jan + 1 month has no 31 Feb: the month ends on 28 Feb, and the last day is the day before.
        expect(addMonthsLastDay("2026-01-31", 1)).toBe("2026-02-27");
    });
});

describe("tab Kontrak (O-AC24)", () => {
    const tab = () => <ContractTab employeeId="emp-1" />;

    it("lists the rows: number, type, category, start, last day, status", async () => {
        renderWith(tab());
        expect(await screen.findByText("K-001")).toBeTruthy();
        expect(mocks.contracts).toHaveBeenCalledWith("emp-1");
        const rows = screen.getAllByRole("row").slice(1);
        expect(rows).toHaveLength(3);
        expect(within(rows[0]!).getByText("PKWT 12 bulan")).toBeTruthy();
        expect(within(rows[0]!).getByText("Berbatas waktu")).toBeTruthy();
        expect(within(rows[0]!).getByText("Ditutup")).toBeTruthy();
        expect(within(rows[1]!).getByText("Tetap")).toBeTruthy();
        expect(within(rows[1]!).getByText("Berlaku")).toBeTruthy();
        expect(within(rows[2]!).getByText("Dibatalkan")).toBeTruthy();
        expect(within(rows[2]!).getByText("Salah input")).toBeTruthy();
    });

    it("has no edit action; Batalkan only for a row that is not cancelled (BR20)", async () => {
        renderWith(tab());
        await screen.findByText("K-001");
        expect(screen.queryByRole("button", { name: /Ubah|Edit/ })).toBeNull();
        expect(screen.getAllByRole("button", { name: /Batalkan/ })).toHaveLength(2);
    });

    it("hides Tambah Kontrak and Batalkan without employee:manage", async () => {
        renderWith(tab(), [PERMISSIONS.employee.read]);
        await screen.findByText("K-001");
        expect(screen.queryByRole("button", { name: /Tambah Kontrak/ })).toBeNull();
        expect(screen.queryByRole("button", { name: /Batalkan/ })).toBeNull();
    });

    it("shows Tambah Kontrak as the one primary action (DS-B01)", async () => {
        renderWith(tab());
        await screen.findByText("K-001");
        const button = screen.getByRole("button", { name: /Tambah Kontrak/ });
        expect(button.className).toContain("bg-primary");
    });

    it("opens the side panel from Tambah Kontrak", async () => {
        renderWith(tab());
        await screen.findByText("K-001");
        fireEvent.click(screen.getByRole("button", { name: /Tambah Kontrak/ }));
        expect(await screen.findByRole("dialog")).toBeTruthy();
    });

    it("shows an empty text and the load error with Coba Lagi", async () => {
        mocks.contracts.mockResolvedValue({ items: [] });
        const { unmount } = renderWith(tab());
        expect(await screen.findByText("Belum ada kontrak.")).toBeTruthy();
        unmount();
        mocks.contracts.mockRejectedValue(new ApiClientError(500, "Gagal", { code: "INTERNAL_SERVER_ERROR" }));
        renderWith(tab());
        expect(await screen.findByText("Gagal memuat data kontrak. Silakan coba lagi.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });

    it("opens the cancel dialog from Batalkan on a live row", async () => {
        renderWith(tab());
        await screen.findByText("K-001");
        fireEvent.click(screen.getAllByRole("button", { name: /Batalkan/ })[0]!);
        expect(screen.getByRole("dialog")).toBeTruthy();
    });
});

describe("panel Tambah Kontrak (O-AC24, O-AC26, O-AC27, O-AC28)", () => {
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
    const number = (value: string) => fireEvent.change(screen.getByLabelText(/Nomor Kontrak/), { target: { value } });
    const submit = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    const panel = (onClose = vi.fn()) => <ContractPanel employeeId="emp-1" open onClose={onClose} />;
    const fillFixed = async () => {
        await pick(/Jenis Kontrak/, "PKWT 12 bulan");
        number("K-010");
        pickDay(/^Tanggal Mulai$/, "15");
    };

    it("offers the active contract types only", async () => {
        renderWith(panel());
        const trigger = screen.getByRole("combobox", { name: /Jenis Kontrak/ }) as HTMLButtonElement;
        await waitFor(() => expect(trigger.disabled).toBe(false));
        fireEvent.click(trigger);
        expect(screen.getByText("PKWT 12 bulan", { selector: "span.font-medium" })).toBeTruthy();
        expect(screen.getByText("PKWTT", { selector: "span.font-medium" })).toBeTruthy();
        expect(screen.queryByText("Kontrak Lama")).toBeNull();
    });

    it("has the fields with required marks and one primary Simpan", () => {
        renderWith(panel());
        const labelOf = (text: string) => screen.getByText(new RegExp(`^${text}\\*?$`));
        for (const text of ["Jenis Kontrak", "Nomor Kontrak", "Tanggal Mulai"]) {
            expect(labelOf(text).textContent, text).toContain("*");
        }
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
    });

    it("fills the end date with start plus N months minus one day (O-AC26)", async () => {
        renderWith(panel());
        await fillFixed();
        submit();
        await waitFor(() => expect(mocks.createContract).toHaveBeenCalledTimes(1));
        const [, body] = mocks.createContract.mock.calls[0]! as [string, Record<string, string>];
        expect(body.start_date).toMatch(/^\d{4}-\d{2}-15$/);
        expect(body.last_day).toBe(addMonthsLastDay(body.start_date!, 12));
        expect(body.last_day).toMatch(/-14$/);
    });

    it("keeps the end date that HR chose, and the server gets it as it is (O-AC26)", async () => {
        renderWith(panel());
        await pick(/Jenis Kontrak/, "PKWT 12 bulan");
        number("K-011");
        pickDay(/^Tanggal Mulai$/, "15");
        pickDay(/^Tanggal Akhir/, "20");
        submit();
        await waitFor(() => expect(mocks.createContract).toHaveBeenCalledTimes(1));
        const [, body] = mocks.createContract.mock.calls[0]! as [string, Record<string, string>];
        expect(body.last_day).toMatch(/^\d{4}-\d{2}-20$/);
    });

    it("sends no end date for a type of the category Tetap (BR17)", async () => {
        renderWith(panel());
        await pick(/Jenis Kontrak/, "PKWTT");
        number("K-012");
        pickDay(/^Tanggal Mulai$/, "15");
        expect(screen.queryByRole("button", { name: /^Tanggal Akhir/ })).toBeNull();
        submit();
        await waitFor(() => expect(mocks.createContract).toHaveBeenCalledTimes(1));
        const [employeeId, body] = mocks.createContract.mock.calls[0]! as [string, Record<string, unknown>];
        expect(employeeId).toBe("emp-1");
        expect(body).toMatchObject({ contract_type_id: ID.permanent, contract_number: "K-012", last_day: null });
        expect(typeof body.idempotency_key).toBe("string");
    });

    it("closes the panel after a confirmed save", async () => {
        const onClose = vi.fn();
        renderWith(panel(onClose));
        await fillFixed();
        submit();
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });

    it("does not send without a number and names the field", async () => {
        renderWith(panel());
        await pick(/Jenis Kontrak/, "PKWT 12 bulan");
        pickDay(/^Tanggal Mulai$/, "15");
        submit();
        expect(await screen.findByText("Nomor kontrak wajib diisi")).toBeTruthy();
        expect(mocks.createContract).not.toHaveBeenCalled();
    });

    it("maps a 409 overlap to the start date field (O-AC24)", async () => {
        mocks.createContract.mockRejectedValue(new ApiClientError(409, "Periode bertabrakan dengan kontrak lain", { code: "CONTRACT_OVERLAP", message: "Periode bertabrakan dengan kontrak lain" }));
        const onClose = vi.fn();
        renderWith(panel(onClose));
        await fillFixed();
        submit();
        expect(await screen.findByText("Periode bertabrakan dengan kontrak lain")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("maps a 422 cap answer to the end date field (O-AC27, O-AC28)", async () => {
        mocks.createContract.mockRejectedValue(new ApiClientError(422, "Total kontrak berbatas waktu melewati batas 5 tahun", { code: "FIXED_TERM_LIMIT", message: "Total kontrak berbatas waktu melewati batas 5 tahun" }));
        const onClose = vi.fn();
        renderWith(panel(onClose));
        await fillFixed();
        submit();
        expect(await screen.findByText("Total kontrak berbatas waktu melewati batas 5 tahun")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("keeps one key through a lost answer: Kirim Ulang resends the same body", async () => {
        mocks.createContract.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline"))).mockResolvedValueOnce(LIVE);
        const onClose = vi.fn();
        renderWith(panel(onClose));
        await fillFixed();
        submit();
        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(await screen.findByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(mocks.createContract).toHaveBeenCalledTimes(2);
        expect(mocks.createContract.mock.calls[1]).toEqual(mocks.createContract.mock.calls[0]);
    });
});

describe("cancel dialog (O-AC13, BR20)", () => {
    it("needs a reason and sends nothing without one", async () => {
        renderWith(<ContractCancelDialog contract={LIVE} open onClose={vi.fn()} />);
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Kontrak" }));
        expect(await within(screen.getByRole("dialog")).findByText("Alasan wajib diisi")).toBeTruthy();
        expect(mocks.cancelContract).not.toHaveBeenCalled();
    });

    it("sends the reason for the row and closes", async () => {
        const onClose = vi.fn();
        renderWith(<ContractCancelDialog contract={LIVE} open onClose={onClose} />);
        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "Salah input" } });
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Kontrak" }));
        await waitFor(() => expect(mocks.cancelContract).toHaveBeenCalledWith("c-live", { reason: "Salah input" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });

    it("shows a 422 detail on the reason and keeps the dialog open", async () => {
        mocks.cancelContract.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "reason", message: "Alasan wajib diisi" }] }),
        );
        renderWith(<ContractCancelDialog contract={LIVE} open onClose={vi.fn()} />);
        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Kontrak" }));
        expect(await screen.findByText("Alasan wajib diisi")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("shows a 422 rule answer without details as one message and keeps the dialog open (DS-M)", async () => {
        mocks.cancelContract.mockRejectedValue(new ApiClientError(422, "Kontrak sudah dibatalkan", { code: "CONTRACT_CANCELLED", message: "Kontrak sudah dibatalkan" }));
        renderWith(<ContractCancelDialog contract={LIVE} open onClose={vi.fn()} />);
        fireEvent.change(screen.getByLabelText(/Alasan/), { target: { value: "x" } });
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Batalkan Kontrak" }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Kontrak sudah dibatalkan"));
        // One channel: the toast. No field error and no form message in the dialog.
        expect(within(screen.getByRole("dialog")).queryAllByRole("alert")).toHaveLength(0);
        expect(screen.getByRole("dialog").querySelector('[aria-invalid="true"]')).toBeNull();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("closes with Kembali and sends nothing", () => {
        const onClose = vi.fn();
        renderWith(<ContractCancelDialog contract={LIVE} open onClose={onClose} />);
        fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Kembali" }));
        expect(onClose).toHaveBeenCalled();
        expect(mocks.cancelContract).not.toHaveBeenCalled();
    });
});
