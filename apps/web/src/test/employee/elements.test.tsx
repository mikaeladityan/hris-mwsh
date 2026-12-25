/** @vitest-environment jsdom */
// T48: one named case per `Elements` row and per permission matrix line of `docs/modules/employee/ui.md` (L230).
// The real list, create page, detail page, edit panel, and status dialog; fakes only for the data hooks, the service
// calls, the lookups, and the router. A row that other test files already pin is listed in the table below with the
// case that pins it, so no row stays without a case that can fail.
//
// Row → case (file: case)
//   List table row ..................... here "List: table row"; employee-list.test.tsx "has one h1 and shows the row values"
//   List filters ....................... here "List: filter options" ; employee-list.test.tsx "asks the query hook with the URL state"
//   List + Tambah Karyawan ............. here "Matrix: + Tambah Karyawan"; employee-list.test.tsx "permission matrix for + Tambah Karyawan"
//   Create: required marks ............. employee-create.test.tsx "marks the always-required fields ..."
//   Create: Perusahaan ... Mode Kerja .. here "Create: select options"
//   Create: Lokasi of the company ...... employee-create.test.tsx "asks the location lookup for the chosen company only"
//   Create: Atasan ..................... here "Create: Atasan"
//   Create: text fields ................ here "Create: text fields"
//   Create: Simpan ..................... employee-create.test.tsx "a valid create"; here "Create: after Simpan"
//   Detail: header, Ringkasan .......... employee-detail.test.tsx "header and Ringkasan"
//   Detail: Ubah Data, Ubah Status ..... here "Matrix"; employee-detail.test.tsx, status-dialog.test.tsx
//   Detail: tab Riwayat Status ......... employee-detail.test.tsx "tab Riwayat Status"
//   Detail: tabs Penempatan, Kontrak ... employee-detail.test.tsx "mounts the ... tab"
//   Edit panel: fields ................. here "Edit panel: six fields"
//   Change state: Status Baru, Alasan .. status-dialog.test.tsx; here "Status dialog: Alasan"
//   Change password, Users badge ....... test/me/change-password.test.tsx, test/user/employee-badge.test.tsx
//   List state in the URL .............. routes.test.ts "validateSearch ..."; use.employee.test.tsx
//   States ............................. here "States"; employee-list.test.tsx "states"; employee-detail.test.tsx "states (BR14)"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeDTO, ResponseEmployeeListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { notificationAtom } from "@/shared/store";

const ID = {
    company: "11111111-1111-4111-8111-111111111111",
    division: "22222222-2222-4222-8222-222222222222",
    position: "33333333-3333-4333-8333-333333333333",
    location: "44444444-4444-4444-8444-444444444444",
    type: "55555555-5555-4555-8555-555555555555",
    work: "66666666-6666-4666-8666-666666666666",
    manager: "77777777-7777-4777-8777-777777777777",
    reason: "88888888-8888-4888-8888-888888888888",
};

const mocks = vi.hoisted(() => ({
    navigate: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    changeStatus: vi.fn(),
    managerQuery: vi.fn(),
    referenceKinds: [] as string[],
    table: {
        search: "",
        setSearch: vi.fn(),
        queryParams: { page: 1, take: 25 } as Record<string, unknown>,
        page: 1,
        take: 25,
        setPage: vi.fn(),
        setCompany: vi.fn(),
        setStatus: vi.fn(),
        setDivision: vi.fn(),
        setLocation: vi.fn(),
        setAccountState: vi.fn(),
        setSort: vi.fn(),
    },
    list: { items: [] as unknown[], total: 0, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() },
    detail: { data: undefined as unknown, isLoading: false, isError: false, error: null as unknown },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
    Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
        createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/employee/employee.service", () => ({ create: mocks.create, update: mocks.update, changeStatus: mocks.changeStatus }));
vi.mock("@/features/employee/use.employee", () => ({
    EMPLOYEE_LIST_TAKE: 25,
    useEmployeeTableState: () => mocks.table,
    useEmployeeQuery: () => mocks.list,
    useEmployeeFormConfig: () => ({ data: { required_fields: [] } }),
    // The group Akun mounts the link buttons (T26); this file does not click them.
    useAccountLinkStateLoader: () => vi.fn(),
    useActionAccountLinkIssue: () => ({ mutateAsync: vi.fn() }),
    useActionAccountLinkVoid: () => ({ mutateAsync: vi.fn() }),
    useEmployeeList: (params: unknown) => {
        mocks.managerQuery(params);
        return { data: { items: [{ id: ID.manager, full_name: "Sari Atasan", employee_number: "MDL1" }] }, isLoading: false };
    },
    useEmployeeDetail: () => ({ ...mocks.detail, refetch: vi.fn() }),
    useEmployeeStatusHistory: () => ({ data: { items: [] }, isLoading: false, isError: false, refetch: vi.fn() }),
    // The list renders the bulk bar for a manager (T25). The bar has its own tests.
    useActionAccountLinkBulk: () => ({ mutateAsync: vi.fn(), isPending: false }),
    useActionAccountLinkPreview: () => ({ mutate: vi.fn(), reset: vi.fn(), data: undefined, isError: false }),
    useActionAccountLinkSelection: () => ({ mutateAsync: vi.fn(), isPending: false }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: ID.company, name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
    useLookupLocations: () => ({ data: { pages: [{ items: [{ id: ID.location, name: "Jakarta", code: "JKT" }] }] }, isLoading: false }),
    useLookupReferenceItems: (kind: string) => {
        mocks.referenceKinds.push(kind);
        const items: Record<string, { id: string; name: string }[]> = {
            employee_type: [{ id: ID.type, name: "Tetap" }],
            work_arrangement: [{ id: ID.work, name: "Kantor" }],
            status_change_reason: [{ id: ID.reason, name: "Pelanggaran disiplin" }],
        };
        return { data: { pages: [{ items: (items[kind] ?? []).map((item) => ({ ...item, code: "X", active: true })) }] }, isLoading: false };
    },
}));
vi.mock("@/features/organization/use.organization", () => ({
    useDivisionLookup: () => ({ data: { items: [{ id: ID.division, name: "Produksi", active: true }] }, isLoading: false }),
    usePositionLookup: () => ({ data: { items: [{ id: ID.position, name: "Operator", active: true }] }, isLoading: false }),
}));
vi.mock("@/features/organization/components/assignment-tab", () => ({ AssignmentTab: () => createElement("div") }));
vi.mock("@/features/organization/components/contract-tab", () => ({ ContractTab: () => createElement("div") }));

import { EmployeeCreate } from "@/features/employee/components/employee-create";
import { EmployeeDetail } from "@/features/employee/components/employee-detail";
import { EmployeeList } from "@/features/employee/components/employee-list";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const ROW = {
    id: "emp-1",
    employee_number: "MDL202612220042",
    full_name: "Budi Santoso",
    preferred_name: "Budi",
    company: { id: ID.company, name: "PT Maju" },
    status: "ACTIVE",
    join_date: "2026-01-05",
    division: { id: ID.division, name: "Produksi" },
    position: { id: ID.position, name: "Operator" },
    location: { id: ID.location, name: "Jakarta" },
} as unknown as ResponseEmployeeListItemDTO;

const EMPLOYEE = {
    id: "emp-1",
    employee_number: "MDL202612220042",
    company: { id: ID.company, name: "PT Maju" },
    status: "ACTIVE",
    full_name: "Budi Santoso",
    preferred_name: "Budi",
    birth_date: "1990-05-17",
    gender: "MALE",
    phone: "08123456789",
    personal_email: "budi.pribadi@example.test",
    join_date: "2026-01-05",
    account: { id: "acc-1", email: "budi@example.test", status: "ACTIVE" },
    primary_assignment: null,
    created_at: "2026-01-05T01:00:00.000Z",
    updated_at: "2026-01-05T01:00:00.000Z",
} as unknown as ResponseEmployeeDTO;

// The roles of the permission matrix. A role holds the union of its keys; `employee:manage` carries `employee:read` (Q9).
const ROLES = {
    "HR viewer": [PERMISSIONS.employee.read],
    "HR operator": [PERMISSIONS.employee.read, PERMISSIONS.employee.manage],
    "HR state owner": [PERMISSIONS.employee.read, PERMISSIONS.employee.statusChange],
    "Master data administrator": [PERMISSIONS.masterData.manage],
    "Any active account": [] as string[],
};

let store = createStore();
function renderWith(ui: ReactNode, permissions: string[]) {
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

const MANAGE = ROLES["HR operator"];
const optionsOf = (label: RegExp) => {
    fireEvent.click(screen.getByRole("combobox", { name: label }));
    const options = Array.from(document.querySelectorAll("[cmdk-item] span.font-medium")).map((node) => node.textContent);
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    return options;
};
const pick = (label: RegExp, option: string) => {
    fireEvent.click(screen.getByRole("combobox", { name: label }));
    fireEvent.click(screen.getByText(option, { selector: "span.font-medium" }));
};
const pickDay = (placeholder: RegExp, day: string) => {
    fireEvent.click(screen.getByRole("button", { name: placeholder }));
    fireEvent.click(screen.getAllByRole("gridcell").map((cell) => cell.querySelector("button")).find((b) => b?.textContent === day)!);
};

beforeEach(() => {
    mocks.referenceKinds.length = 0;
    Object.assign(mocks.table, { search: "", page: 1, take: 25, queryParams: { page: 1, take: 25 } });
    Object.assign(mocks.list, { items: [ROW], total: 1, isLoading: false, isFetching: false, isError: false });
    Object.assign(mocks.detail, { data: EMPLOYEE, isLoading: false, isError: false, error: null });
    mocks.create.mockResolvedValue({ id: "emp-new" });
    mocks.update.mockResolvedValue(EMPLOYEE);
    mocks.changeStatus.mockResolvedValue({ ...EMPLOYEE, status: "SUSPENDED" });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("List `/employee` (employee/ui.md → Elements → List)", () => {
    it("List: table row shows number, name, company, division, position, location, and the status badge (E-AC24, E-AC25)", () => {
        renderWith(<EmployeeList />, MANAGE);
        const headers = screen.getAllByRole("columnheader").map((header) => header.textContent);
        for (const label of ["Nomor", "Nama", "Perusahaan", "Divisi", "Posisi", "Lokasi", "Status"]) expect(headers.join("|"), label).toContain(label);
        const row = screen.getAllByRole("row")[1]!;
        for (const value of ["MDL202612220042", "Budi Santoso", "PT Maju", "Produksi", "Operator", "Jakarta"]) expect(within(row).getByText(value), value).toBeTruthy();
        expect(within(row).getByRole("link", { name: "MDL202612220042" }).getAttribute("href")).toBe("/employee/emp-1");
    });

    it("List: filter options come from the lookups and each choice goes to the URL state (E-AC34)", () => {
        renderWith(<EmployeeList />, MANAGE);
        expect(screen.getByLabelText("Cari karyawan").getAttribute("placeholder")).toBe("Cari nama atau nomor");
        expect(optionsOf(/^Perusahaan$/)).toEqual(["PT Maju"]);
        expect(optionsOf(/^Divisi$/)).toEqual(["Produksi"]);
        expect(optionsOf(/^Lokasi$/)).toEqual(["Jakarta"]);
        pick(/^Perusahaan$/, "PT Maju");
        pick(/^Divisi$/, "Produksi");
        pick(/^Lokasi$/, "Jakarta");
        expect(mocks.table.setCompany).toHaveBeenCalledWith(ID.company);
        expect(mocks.table.setDivision).toHaveBeenCalledWith(ID.division);
        expect(mocks.table.setLocation).toHaveBeenCalledWith(ID.location);
    });
});

describe("Create `/employee/new` (employee/ui.md → Elements → Create)", () => {
    it("Create: each select shows the items of its own lookup, and the kinds are employee_type and work_arrangement (E-AC11)", () => {
        renderWith(<EmployeeCreate />, MANAGE);
        expect(optionsOf(/Perusahaan/)).toEqual(["PT Maju"]);
        expect(optionsOf(/Divisi/)).toEqual(["Produksi"]);
        expect(optionsOf(/Posisi/)).toEqual(["Operator"]);
        expect(optionsOf(/Tipe Karyawan/)).toEqual(["Tetap"]);
        expect(optionsOf(/Mode Kerja/)).toEqual(["Kantor"]);
        expect(new Set(mocks.referenceKinds)).toEqual(new Set(["employee_type", "work_arrangement"]));
    });

    it("Create: Atasan is optional, waits for the company, asks for 20 employees of that company, and sends manager_id", async () => {
        renderWith(<EmployeeCreate />, MANAGE);
        expect((screen.getByRole("combobox", { name: /Atasan/ }) as HTMLButtonElement).disabled).toBe(true);
        pick(/Perusahaan/, "PT Maju");
        expect(mocks.managerQuery).toHaveBeenLastCalledWith(expect.objectContaining({ company_id: ID.company, take: 20 }));
        expect(optionsOf(/Atasan/)).toEqual(["Sari Atasan (MDL1)"]);

        fireEvent.change(screen.getByLabelText(/Nama Lengkap/), { target: { value: "Budi Santoso" } });
        fireEvent.change(screen.getByLabelText("Email (opsional)"), { target: { value: "budi@example.test" } });
        pickDay(/^Tanggal Bergabung$/, "15");
        pick(/Divisi/, "Produksi");
        pick(/Posisi/, "Operator");
        pick(/Lokasi/, "Jakarta");
        pick(/Tipe Karyawan/, "Tetap");
        pick(/Mode Kerja/, "Kantor");
        pick(/Atasan/, "Sari Atasan (MDL1)");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
        expect(mocks.create.mock.calls[0]![0]).toMatchObject({ manager_id: ID.manager });
    });

    it("Create: text fields are Nama Lengkap, Nama Panggilan, Tanggal Lahir, Jenis Kelamin, Telepon, Email Pribadi, Tanggal Bergabung, and Email (E-AC14, E-AC17)", () => {
        renderWith(<EmployeeCreate />, MANAGE);
        for (const label of [/Nama Lengkap/, /Nama Panggilan/, /Telepon/, /Email Pribadi/, /^Email \(opsional\)$/]) expect(screen.getByLabelText(label), String(label)).toBeTruthy();
        for (const label of [/^Tanggal Lahir$/, /^Tanggal Bergabung$/]) expect(screen.getByRole("button", { name: label }), String(label)).toBeTruthy();
        expect(screen.getByRole("combobox", { name: /Jenis Kelamin/ })).toBeTruthy();
    });

    async function submitValid() {
        fireEvent.change(screen.getByLabelText(/Nama Lengkap/), { target: { value: "Budi Santoso" } });
        fireEvent.change(screen.getByLabelText("Email (opsional)"), { target: { value: "budi@example.test" } });
        pickDay(/^Tanggal Bergabung$/, "15");
        pick(/Perusahaan/, "PT Maju");
        pick(/Divisi/, "Produksi");
        pick(/Posisi/, "Operator");
        pick(/Lokasi/, "Jakarta");
        pick(/Tipe Karyawan/, "Tetap");
        pick(/Mode Kerja/, "Kantor");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    }

    it("Create: after Simpan the page opens the detail and the toast says only that the employee was made (E-AC11, EA-AC1)", async () => {
        renderWith(<EmployeeCreate />, MANAGE);
        await submitValid();
        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith(expect.objectContaining({ to: "/employee/$id", params: { id: "emp-new" } })));
        // The state updater marks only this navigation (EA-AC1); a navigation from the list carries none.
        const { state } = mocks.navigate.mock.calls[0]![0] as { state: (previous: object) => object };
        expect(state({})).toEqual({ accountCreated: true });
        expect(store.get(notificationAtom)).toMatchObject({ message: "Karyawan dibuat" });
        expect(JSON.stringify(mocks.create.mock.calls[0]![0])).not.toMatch(/password|kata_sandi/i);
    });

    it("Create: a 403 on the Jabatan shows the server text as a form message and keeps the page (DS-M)", async () => {
        const text = "Anda belum memegang semua izin Jabatan ini.";
        mocks.create.mockRejectedValue(new ApiClientError(403, text, { code: "FORBIDDEN", message: text }));
        renderWith(<EmployeeCreate />, MANAGE);
        await submitValid();
        expect(await screen.findByText(text)).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});

describe("Detail `/employee/$id` (employee/ui.md → Elements → Detail, Edit data panel, Change state dialog)", () => {
    it("Edit panel: six fields (full_name, preferred_name, birth_date, gender, phone, personal_email) and a changed personal email is sent (E-AC33, E-AC3)", async () => {
        renderWith(<EmployeeDetail id="emp-1" onTabChange={vi.fn()} />, MANAGE);
        fireEvent.click(screen.getByRole("button", { name: "Ubah Data" }));
        const panel = within(screen.getByRole("dialog"));
        for (const label of [/Nama Lengkap/, /Nama Panggilan/, /Telepon/, /Email Pribadi/]) expect(panel.getByLabelText(label), String(label)).toBeTruthy();
        expect(panel.getByRole("button", { name: /Tanggal Lahir/ })).toBeTruthy();
        expect(panel.getByRole("combobox", { name: /Jenis Kelamin/ })).toBeTruthy();
        expect((panel.getByLabelText(/Email Pribadi/) as HTMLInputElement).value).toBe("budi.pribadi@example.test");
        fireEvent.change(panel.getByLabelText(/Email Pribadi/), { target: { value: "baru@example.test" } });
        fireEvent.click(panel.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.update).toHaveBeenCalledWith("emp-1", { personal_email: "baru@example.test" }));
    });

    it("Status dialog: Alasan lists the items of the kind status_change_reason (E-AC9)", () => {
        renderWith(<EmployeeDetail id="emp-1" onTabChange={vi.fn()} />, [...MANAGE, PERMISSIONS.employee.statusChange]);
        fireEvent.click(screen.getByRole("button", { name: "Ubah Status" }));
        expect(optionsOf(/Alasan/)).toEqual(["Pelanggaran disiplin"]);
        expect(mocks.referenceKinds).toContain("status_change_reason");
    });
});

describe("Permission matrix (employee/ui.md → Permission matrix)", () => {
    // Line "read list and detail (employee:read)": the route guard decides (routes.test.ts); the page shows its data
    // to the roles below that hold the key. The other lines show or hide an action.
    const EXPECTED = {
        "HR viewer": { add: false, editData: false, changeState: false },
        "HR operator": { add: true, editData: true, changeState: false },
        "HR state owner": { add: false, editData: false, changeState: true },
        "Master data administrator": { add: false, editData: false, changeState: false },
        "Any active account": { add: false, editData: false, changeState: false },
    } as const;

    it.each(Object.entries(ROLES))("Matrix: %s sees + Tambah Karyawan (create employee) only with employee:manage", (role, permissions) => {
        renderWith(<EmployeeList />, permissions);
        expect(screen.queryByRole("link", { name: /Tambah Karyawan/ }) !== null, role).toBe(EXPECTED[role as keyof typeof EXPECTED].add);
    });

    it.each(Object.entries(ROLES))("Matrix: %s sees Ubah Data (edit data) only with employee:manage and Ubah Status (change state) only with employee:status:change", (role, permissions) => {
        renderWith(<EmployeeDetail id="emp-1" onTabChange={vi.fn()} />, permissions);
        const expected = EXPECTED[role as keyof typeof EXPECTED];
        expect(screen.queryByRole("button", { name: "Ubah Data" }) !== null, `${role} Ubah Data`).toBe(expected.editData);
        expect(screen.queryByRole("button", { name: "Ubah Status" }) !== null, `${role} Ubah Status`).toBe(expected.changeState);
    });

    it("Matrix: a role that holds several keys sees the union (HR operator plus state owner)", () => {
        renderWith(<EmployeeDetail id="emp-1" onTabChange={vi.fn()} />, [...ROLES["HR operator"], PERMISSIONS.employee.statusChange]);
        expect(screen.getByRole("button", { name: "Ubah Data" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Ubah Status" })).toBeTruthy();
    });
});

describe("States (employee/ui.md → States)", () => {
    it("States: the list shows a skeleton while it loads, and the detail shows skeleton blocks (DS-G)", () => {
        Object.assign(mocks.list, { items: [], total: 0, isLoading: true });
        renderWith(<EmployeeList />, MANAGE);
        expect(document.querySelector('[data-slot="skeleton"]')).not.toBeNull();
        expect(screen.queryByRole("row", { name: /MDL202612220042/ })).toBeNull();
        cleanup();
        Object.assign(mocks.detail, { data: undefined, isLoading: true });
        renderWith(<EmployeeDetail id="emp-1" onTabChange={vi.fn()} />, MANAGE);
        expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
    });

    it("States: the empty list says Belum ada karyawan. with + Tambah Karyawan for employee:manage only", () => {
        Object.assign(mocks.list, { items: [], total: 0 });
        renderWith(<EmployeeList />, MANAGE);
        expect(screen.getByText("Belum ada karyawan.")).toBeTruthy();
        expect(screen.getAllByRole("link", { name: /Tambah Karyawan/ }).length).toBeGreaterThan(0);
        cleanup();
        renderWith(<EmployeeList />, ROLES["HR viewer"]);
        expect(screen.getByText("Belum ada karyawan.")).toBeTruthy();
        expect(screen.queryByRole("link", { name: /Tambah Karyawan/ })).toBeNull();
    });
});
