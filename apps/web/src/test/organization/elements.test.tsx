/** @vitest-environment jsdom */
// T48: one named case per `Elements` row and per permission matrix line of `docs/modules/organization/ui.md` (L230).
// The real tabs, page, panel, and list; fakes only for the service calls, the lookups, and the router. A row that
// another test file pins is listed below with the case that pins it.
//
// Row → case (file: case)
//   Tab Penempatan: Table ............... here "Penempatan: table columns"
//   Tab Penempatan: Per tanggal ......... assignment.test.tsx "asks the API for the rows that apply on the date"
//   Tab Penempatan: Tambah, Batalkan .... here "Matrix"; assignment.test.tsx "has no edit action; Batalkan only ..."
//   Page: Fields, Simpan ................ assignment.test.tsx "sends the command with one key ..."
//   Page: Lookups, Lists ................ here "Page: lookups and lists"
//   Page: Form hint ..................... assignment.test.tsx "shows what the new row closes"
//   Tab Kontrak: Table .................. contract.test.tsx "lists the rows ..."
//   Tab Kontrak: Tambah, Panel, Batalkan  contract.test.tsx; here "Matrix"
//   Worklist: Table, Filters ............ expiring.test.tsx "worklist rows", "filters in the URL"
//   Jenis Kontrak: Table, Panel, Hapus .. contract-type.test.tsx; here "Matrix"
//   URL list state ...................... test/employee/routes.test.ts "validateSearch ..."
//   Forms (server error map) ............ assignment.test.tsx, contract.test.tsx, contract-type.test.tsx
//   States .............................. here "States"; expiring.test.tsx "states"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseAssignmentDTO, ResponseContractDTO, ResponseContractTypeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
    assignments: vi.fn(),
    contracts: vi.fn(),
    contractTypes: vi.fn(),
    managerQuery: vi.fn(),
    locationFilter: vi.fn(),
    referenceKinds: [] as string[],
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => vi.fn(),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/organization/organization.service", () => ({
    assignments: mocks.assignments,
    contracts: mocks.contracts,
    contractTypes: mocks.contractTypes,
    divisions: async () => ({ items: [{ id: "div-1", name: "Produksi", active: true }] }),
    positions: async () => ({ items: [{ id: "pos-1", name: "Operator", active: true }] }),
}));
vi.mock("@/features/employee/use.employee", () => ({
    useEmployeeDetail: () => ({ data: { id: "emp-1", company: { id: "co-1", name: "PT Maju" } }, isLoading: false }),
    useEmployeeList: (params: unknown) => {
        mocks.managerQuery(params);
        return { data: { items: [{ id: "mgr-1", full_name: "Sari Atasan", employee_number: "MDL1" }] }, isLoading: false };
    },
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupLocations: (filters: unknown) => {
        mocks.locationFilter(filters);
        return { data: { pages: [{ items: [{ id: "loc-1", name: "Jakarta", code: "JKT" }] }] }, isLoading: false };
    },
    useLookupReferenceItems: (kind: string) => {
        mocks.referenceKinds.push(kind);
        const items: Record<string, string> = { assignment_type: "Utama", employee_type: "Tetap", work_arrangement: "Kantor" };
        return { data: { pages: [{ items: [{ id: `ref-${kind}`, name: items[kind] ?? kind, code: "X", active: true }] }] }, isLoading: false };
    },
}));

import { AssignmentForm } from "@/features/organization/components/assignment-form";
import { AssignmentTab } from "@/features/organization/components/assignment-tab";
import { ContractTab } from "@/features/organization/components/contract-tab";
import { ContractTypeList } from "@/features/organization/components/contract-type-list";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const ref = (name: string) => ({ id: `ref-${name}`, name });
const ASSIGNMENT = {
    id: "a-1",
    employee_id: "emp-1",
    assignment_type: ref("Utama"),
    priority: 1,
    start_date: "2026-06-01",
    end_date: "2026-12-31",
    division: ref("Produksi"),
    position: ref("Operator"),
    location: ref("Jakarta"),
    employee_type: ref("Tetap"),
    work_arrangement: ref("Kantor"),
    manager: { id: "mgr-1", employee_number: "MDL1", full_name: "Sari Atasan" },
    decided_by_name: "Rina HR",
    cancelled: null,
    created_at: "2026-05-01T01:00:00.000Z",
} as unknown as ResponseAssignmentDTO;
const CONTRACT = {
    id: "c-1",
    employee_id: "emp-1",
    contract_type: ref("PKWT 12 bulan"),
    category: "FIXED_TERM",
    contract_number: "K-001",
    start_date: "2026-01-01",
    last_day: "2026-12-31",
    cancelled: null,
    created_at: "2026-01-01T01:00:00.000Z",
} as unknown as ResponseContractDTO;
const TYPE = { id: "t-1", name: "PKWT 12 bulan", category: "FIXED_TERM", default_months: 12, active: true } as ResponseContractTypeDTO;

// The columns of the permission matrix of organization/ui.md.
const ROLES: Record<string, string[]> = {
    "HR operator": [PERMISSIONS.employee.read, PERMISSIONS.employee.manage],
    Reader: [PERMISSIONS.employee.read],
    "Data master admin": [PERMISSIONS.masterData.manage],
    "Active account, no key": [] as string[],
};

function renderWith(ui: ReactNode, permissions: string[]) {
    const store = createStore();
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
    mocks.referenceKinds.length = 0;
    mocks.assignments.mockResolvedValue({ items: [ASSIGNMENT] });
    mocks.contracts.mockResolvedValue({ items: [CONTRACT] });
    mocks.contractTypes.mockResolvedValue({ items: [TYPE], total: 1, page: 1, take: 100 });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("Tab Penempatan and page Tambah Penempatan (organization/ui.md → Elements)", () => {
    it("Penempatan: table columns are type, division, position, location, employee type, work arrangement, manager, period, and status (O-AC1, O-AC4, O-AC14)", async () => {
        renderWith(<AssignmentTab employeeId="emp-1" onAsOfChange={vi.fn()} />, ROLES["HR operator"]);
        await screen.findByText("Produksi");
        const row = screen.getAllByRole("row")[1]!;
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        for (const label of ["Tipe", "Divisi", "Posisi", "Lokasi", "Tipe Karyawan", "Mode Kerja", "Atasan", "Mulai", "Berakhir pada", "Status"]) {
            expect(headers, label).toContain(label);
        }
        for (const value of ["Utama", "Produksi", "Operator", "Jakarta", "Tetap", "Kantor", "Sari Atasan"]) expect(within(row).getByText(value), value).toBeTruthy();
        expect(mocks.assignments).toHaveBeenCalledWith("emp-1", undefined);
    });

    it("Page: lookups and lists fill the selects: divisions and positions, locations of the company, and the kinds assignment_type, employee_type, work_arrangement (O-AC21, O-AC35)", async () => {
        renderWith(<AssignmentForm employeeId="emp-1" />, ROLES["HR operator"]);
        await waitFor(() => expect((screen.getByRole("combobox", { name: /Divisi/ }) as HTMLButtonElement).disabled).toBe(false));
        expect(new Set(mocks.referenceKinds)).toEqual(new Set(["assignment_type", "employee_type", "work_arrangement"]));
        expect(mocks.locationFilter).toHaveBeenLastCalledWith({ company_id: "co-1" });
        // The manager options are the employees of the company of this employee, 20 at most.
        expect(mocks.managerQuery).toHaveBeenLastCalledWith(expect.objectContaining({ company_id: "co-1", take: 20 }));
    });
});

describe("Permission matrix (organization/ui.md → Permission matrix)", () => {
    const CAN_ADD = { "HR operator": true, Reader: false, "Data master admin": false, "Active account, no key": false } as const;
    const CAN_CHANGE_TYPES = { "HR operator": false, Reader: false, "Data master admin": true, "Active account, no key": false } as const;

    // Line "View assignments and contracts": the reads wait for `employee:read`; without it the tab asks the API for nothing.
    it.each(Object.entries(ROLES))("Matrix: %s views the assignments and the contracts only with employee:read", async (role, permissions) => {
        const allowed = permissions.includes(PERMISSIONS.employee.read);
        renderWith(<AssignmentTab employeeId="emp-1" onAsOfChange={vi.fn()} />, permissions);
        expect(await screen.findByText(allowed ? "Produksi" : "Belum ada penempatan."), `${role} assignments`).toBeTruthy();
        cleanup();
        renderWith(<ContractTab employeeId="emp-1" />, permissions);
        expect(await screen.findByText(allowed ? "K-001" : "Belum ada kontrak."), `${role} contracts`).toBeTruthy();
        expect(mocks.assignments).toHaveBeenCalledTimes(allowed ? 1 : 0);
        expect(mocks.contracts).toHaveBeenCalledTimes(allowed ? 1 : 0);
    });

    // Line "Add or cancel assignment or contract": the buttons need `employee:manage`.
    it.each(Object.entries(ROLES))("Matrix: %s sees Tambah and Batalkan on assignments and contracts only with employee:manage", async (role, permissions) => {
        const allowed = CAN_ADD[role as keyof typeof CAN_ADD];
        const reads = permissions.includes(PERMISSIONS.employee.read);
        renderWith(<AssignmentTab employeeId="emp-1" onAsOfChange={vi.fn()} />, permissions);
        if (reads) await screen.findByText("Produksi");
        expect(screen.queryByRole("link", { name: /Tambah Penempatan/ }) !== null, `${role} add assignment`).toBe(allowed);
        expect(screen.queryByRole("button", { name: /Batalkan penempatan/ }) !== null, `${role} cancel assignment`).toBe(allowed);
        cleanup();
        renderWith(<ContractTab employeeId="emp-1" />, permissions);
        if (reads) await screen.findByText("K-001");
        expect(screen.queryByRole("button", { name: /Tambah Kontrak/ }) !== null, `${role} add contract`).toBe(allowed);
        expect(screen.queryByRole("button", { name: /Batalkan/ }) !== null, `${role} cancel contract`).toBe(allowed);
    });

    it.each(Object.entries(ROLES))("Matrix: %s views contract types (lookup, no key) and changes them only with master-data:manage", async (role, permissions) => {
        renderWith(<ContractTypeList />, permissions);
        expect(await screen.findByText("PKWT 12 bulan")).toBeTruthy();
        const allowed = CAN_CHANGE_TYPES[role as keyof typeof CAN_CHANGE_TYPES];
        expect(screen.queryByRole("button", { name: /Tambah Jenis Kontrak/ }) !== null, `${role} add`).toBe(allowed);
        expect(screen.queryByRole("button", { name: "Aksi" }) !== null, `${role} row menu`).toBe(allowed);
    });

    it("Matrix: the division and position lookups load for an account with no key (the page asks them without a key check)", async () => {
        renderWith(<AssignmentForm employeeId="emp-1" />, ROLES["Active account, no key"]);
        await waitFor(() => expect((screen.getByRole("combobox", { name: /Posisi/ }) as HTMLButtonElement).disabled).toBe(false));
    });
});

describe("States (organization/ui.md → States)", () => {
    it("States: the tabs and the Jenis Kontrak list show a skeleton while they load", async () => {
        const pending = new Promise<never>(() => undefined);
        mocks.assignments.mockReturnValue(pending);
        mocks.contracts.mockReturnValue(pending);
        mocks.contractTypes.mockReturnValue(pending);
        for (const ui of [<AssignmentTab key="a" employeeId="emp-1" onAsOfChange={vi.fn()} />, <ContractTab key="c" employeeId="emp-1" />, <ContractTypeList key="t" />]) {
            renderWith(ui, ROLES["HR operator"]);
            await waitFor(() => expect(document.querySelector('[data-slot="skeleton"]')).not.toBeNull());
            cleanup();
        }
    });

    it("States: the empty texts are Belum ada penempatan., Belum ada kontrak., and Belum ada jenis kontrak.", async () => {
        mocks.assignments.mockResolvedValue({ items: [] });
        mocks.contracts.mockResolvedValue({ items: [] });
        mocks.contractTypes.mockResolvedValue({ items: [], total: 0, page: 1, take: 100 });
        renderWith(<AssignmentTab employeeId="emp-1" onAsOfChange={vi.fn()} />, ROLES["HR operator"]);
        expect(await screen.findByText("Belum ada penempatan.")).toBeTruthy();
        cleanup();
        renderWith(<ContractTab employeeId="emp-1" />, ROLES["HR operator"]);
        expect(await screen.findByText("Belum ada kontrak.")).toBeTruthy();
        cleanup();
        renderWith(<ContractTypeList />, ROLES["Data master admin"]);
        expect(await screen.findByText("Belum ada jenis kontrak.")).toBeTruthy();
    });

    it("States: a failed load shows an inline retry in each of the three", async () => {
        const fail = new Error("down");
        mocks.assignments.mockRejectedValue(fail);
        mocks.contracts.mockRejectedValue(fail);
        mocks.contractTypes.mockRejectedValue(fail);
        for (const ui of [<AssignmentTab key="a" employeeId="emp-1" onAsOfChange={vi.fn()} />, <ContractTab key="c" employeeId="emp-1" />, <ContractTypeList key="t" />]) {
            renderWith(ui, ROLES["HR operator"]);
            expect(await screen.findByRole("button", { name: "Coba Lagi" })).toBeTruthy();
            cleanup();
        }
    });
});
