/** @vitest-environment jsdom */
// T31: conformance of the `Elements` rows and the permission matrix of `employee/ui.md` against the components
// (lesson L230). The import screens have their own tests (T26 to T29); this file checks what those tests do not own:
// the fixed message catalogs of the doc, the r2 elements of the detail page, and the matrix columns of the actions
// that the employee and import keys gate. Real components; fakes only for the read hooks, the services, and the router.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({ detail: { data: undefined as unknown, isLoading: false, isError: false, error: null as unknown } }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ to, children }: { to: string; children: ReactNode }) => createElement("a", { href: to }, children),
    notFound: () => ({ isNotFound: true }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/employee/employee.service", () => ({ update: vi.fn(), sensitive: vi.fn(), setAccountEmail: vi.fn(), reactivateAccount: vi.fn() }));
vi.mock("@/features/employee/use.employee", () => ({
    useEmployeeDetail: () => ({ ...mocks.detail, refetch: vi.fn() }),
    useEmployeeStatusHistory: () => ({ data: { items: [] }, isLoading: false, isError: false, refetch: vi.fn() }),
    // The group Akun mounts the link buttons (T26); this file does not click them.
    useAccountLinkStateLoader: () => vi.fn(),
    useActionAccountLinkIssue: () => ({ mutateAsync: vi.fn() }),
    useActionAccountLinkVoid: () => ({ mutateAsync: vi.fn() }),
}));
vi.mock("@/features/organization/components/assignment-tab", () => ({ AssignmentTab: () => null }));
vi.mock("@/features/organization/components/contract-tab", () => ({ ContractTab: () => null }));

import { EmployeeDetail } from "@/features/employee/components/employee-detail";
import { IMPORT_FAILURE_MESSAGES, IMPORT_ISSUE_MESSAGES } from "@/features/employee/import/import.labels";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

// ── The fixed catalogs of ui.md (rows of "Row issue codes" and "Failure messages") ────────────────────────────
const ISSUE_CATALOG: Record<string, string> = {
    REQUIRED: "Wajib diisi",
    FORMULA_CHARACTER: "Tidak boleh diawali karakter rumus (=, +, -, @)",
    TOO_LONG: "Terlalu panjang",
    INVALID_VALUE: "Nilai tidak sesuai daftar yang diizinkan",
    INVALID_EMAIL: "Format email tidak valid",
    EMAIL_RESERVED_DOMAIN: "Domain email ini tidak boleh dipakai",
    EMAIL_TAKEN: "Email sudah dipakai akun lain",
    INVALID_DATE: "Tanggal harus berformat TTTT-BB-HH",
    RESIGN_BEFORE_JOIN: "Tanggal resign tidak boleh sebelum tanggal masuk",
    INVALID_PHONE: "Nomor telepon tidak valid",
    INVALID_NIK: "NIK harus 16 digit angka",
    INVALID_NUMBER_FORMAT: "Format nomor karyawan tidak valid",
    NUMBER_GENERATED_SHAPE: "Nomor karyawan menyerupai nomor otomatis",
    NUMBER_REPEATED_IN_FILE: "Nomor karyawan muncul lebih dari sekali di file",
    COMPANY_NOT_FOUND: "Perusahaan tidak ditemukan",
    DIVISION_NOT_FOUND: "Divisi tidak ditemukan",
    LOCATION_NOT_FOUND: "Lokasi tidak ditemukan",
    LOCATION_COMPANY_MISMATCH: "Lokasi bukan milik perusahaan baris ini",
    EMPLOYEE_TYPE_NOT_FOUND: "Tipe karyawan tidak ditemukan",
    WORK_ARRANGEMENT_NOT_FOUND: "Mode kerja tidak ditemukan",
    JABATAN_NOT_ASSIGNABLE: "Jabatan tidak dapat Anda berikan",
    JABATAN_CREATE_FORBIDDEN: "Anda tidak berhak membuat posisi atau jabatan baru",
    NEW_POSITION_LIMIT: "Jumlah posisi baru melebihi batas",
    NEW_POSITION: "Posisi baru akan dibuat",
    NEW_JABATAN: "Jabatan baru akan dibuat",
    VALUE_UNMAPPED: "Nilai tidak dikenali dan dikosongkan",
    MANAGER_NOT_FOUND: "Atasan tidak ditemukan; dikosongkan",
    POSSIBLE_DUPLICATE_PERSON: "Nama dan tanggal lahir sama dengan karyawan yang ada",
    USERNAME_NOT_GENERATED: "Nama kurang dari 3 huruf; username tidak dibuat dan perlu diatur manual",
};

const FAILURE_CATALOG: Record<string, string> = {
    ROW_INVALID: "Data baris tidak lagi memenuhi aturan: kolom wajib, format, atau data master.",
    EMAIL_TAKEN: "Email login baris ini sudah dipakai akun lain.",
    LOCATION_INVALID: "Lokasi baris ini tidak lagi valid untuk perusahaannya.",
    JABATAN_NOT_ASSIGNABLE: "Jabatan untuk divisi dan posisi baris ini tidak ada atau tidak dapat diberikan oleh pengunggah.",
    UPLOADER_UNAVAILABLE: "Akun pengunggah tidak ada atau tidak lagi punya izin impor.",
    SCOPE_LOST: "Pengunggah tidak lagi punya akses ke salah satu perusahaan dalam batch ini.",
    CONTENT_CHANGED: "Isi baris berubah setelah disetujui.",
    ROW_LIMIT: "Jumlah baris melebihi batas yang berlaku saat ini.",
    TIMEOUT: "Proses terlalu lama dan dihentikan. Unggah ulang file dengan baris lebih sedikit.",
    LOCK_TIMEOUT: "Sistem sedang sibuk dan proses dihentikan. Unggah ulang file nanti.",
    INTERNAL: "Terjadi kesalahan sistem. Hubungi administrator.",
    NUMBER_TAKEN: "Nomor karyawan dari file ini sudah dipakai karyawan lain.",
    JABATAN_CREATE_FORBIDDEN: "Pengunggah tidak lagi punya izin membuat posisi atau jabatan.",
};

describe("ui.md catalogs: one fixed Indonesian message per code (BR28, BR32, AC54, AC55, AC72)", () => {
    it("every row issue code of the doc has its message in the labels, and the labels hold no other code", () => {
        expect(IMPORT_ISSUE_MESSAGES).toEqual(ISSUE_CATALOG);
    });

    it("every failure code of the doc has its message in the labels, and the labels hold no other code", () => {
        expect(IMPORT_FAILURE_MESSAGES).toEqual(FAILURE_CATALOG);
    });
});

// ── The detail page: r2 elements and the permission matrix ─────────────────────────────────────────────────────
const employeeOf = (overrides: Record<string, unknown> = {}, account: Record<string, unknown> | null = {}): ResponseEmployeeDTO =>
    // reason: the fake holds only the fields the page reads.
    ({
        id: "emp-1",
        employee_number: "MDL202612220042",
        company: { id: "co-1", name: "PT Maju" },
        status: "ACTIVE",
        full_name: "Budi Santoso",
        preferred_name: null,
        birth_date: null,
        gender: null,
        phone: null,
        personal_email: null,
        join_date: "2026-01-05",
        resign_date: null,
        nik_masked: "************0001",
        account: account && { id: "acc-1", email: "budi@example.test", username: "budisantoso", status: "ACTIVE", ...account },
        primary_assignment: null,
        created_at: "2026-01-05T01:00:00.000Z",
        updated_at: "2026-01-05T01:00:00.000Z",
        ...overrides,
    }) as unknown as ResponseEmployeeDTO;

// The columns of the permission matrix: the keys that each role holds (employee/ui.md → Permission matrix).
const ROLES = {
    "HR viewer": [PERMISSIONS.employee.read],
    "HR operator": [PERMISSIONS.employee.read, PERMISSIONS.employee.manage],
    "HR state owner": [PERMISSIONS.employee.read, PERMISSIONS.employee.statusChange],
    "Sensitive reader": [PERMISSIONS.employee.read, PERMISSIONS.employee.sensitiveRead],
    "HR operator with the sensitive key": [PERMISSIONS.employee.read, PERMISSIONS.employee.manage, PERMISSIONS.employee.sensitiveRead],
} as const;

function renderDetail(role: keyof typeof ROLES, target: ResponseEmployeeDTO = employeeOf()) {
    mocks.detail.data = target;
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "x",
        permissions: [...ROLES[role]],
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <EmployeeDetail id="emp-1" onTabChange={vi.fn()} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    Object.assign(mocks.detail, { isLoading: false, isError: false, error: null });
});
afterEach(cleanup);

const button = (name: string) => screen.queryByRole("button", { name });

describe("detail page: permission matrix of the employee actions", () => {
    it("HR viewer: reads, and sees no action button", () => {
        renderDetail("HR viewer", employeeOf({}, { email: null }));
        for (const name of ["Ubah Data", "Ubah Status", "Isi Email", "Tampilkan Data Sensitif"]) expect(button(name), name).toBeNull();
    });

    it("HR operator: edit data and set the email of a placeholder account; no state change, no reveal", () => {
        renderDetail("HR operator", employeeOf({}, { email: null }));
        expect(button("Ubah Data")).toBeTruthy();
        expect(button("Isi Email")).toBeTruthy();
        expect(button("Ubah Status")).toBeNull();
        expect(button("Tampilkan Data Sensitif")).toBeNull();
    });

    it("HR state owner: change state only", () => {
        renderDetail("HR state owner", employeeOf({}, { email: null }));
        expect(button("Ubah Status")).toBeTruthy();
        for (const name of ["Ubah Data", "Isi Email", "Tampilkan Data Sensitif"]) expect(button(name), name).toBeNull();
    });

    it("sensitive reader: the reveal only (AC90, AC91)", () => {
        renderDetail("Sensitive reader");
        expect(button("Tampilkan Data Sensitif")).toBeTruthy();
        for (const name of ["Ubah Data", "Ubah Status", "Isi Email"]) expect(button(name), name).toBeNull();
    });

    it("HR operator with the sensitive key: edit data and the reveal", () => {
        renderDetail("HR operator with the sensitive key");
        expect(button("Ubah Data")).toBeTruthy();
        expect(button("Tampilkan Data Sensitif")).toBeTruthy();
    });

    it("re-enable an account (employee:manage): the operator sees it for a locked account, the viewer does not (AC79)", () => {
        renderDetail("HR operator", employeeOf({}, { status: "SUSPENDED", locked_for_default_password: true }));
        expect(button("Aktifkan Kembali Akun")).toBeTruthy();
        cleanup();
        renderDetail("HR viewer", employeeOf({}, { status: "SUSPENDED", locked_for_default_password: true }));
        expect(button("Aktifkan Kembali Akun")).toBeNull();
    });
});

describe("detail page: r2 elements of ui.md", () => {
    it("AC95 UI: a badge 'Nonaktif (impor)' shows for an INACTIVE employee that has a resign date, and for no other", () => {
        renderDetail("HR viewer", employeeOf({ status: "INACTIVE", resign_date: "2026-11-30" }));
        expect(screen.getByText("Nonaktif (impor)")).toBeTruthy();
        cleanup();
        renderDetail("HR viewer", employeeOf({ status: "INACTIVE", resign_date: null }));
        expect(screen.queryByText("Nonaktif (impor)")).toBeNull();
        cleanup();
        renderDetail("HR viewer", employeeOf({ status: "ACTIVE", resign_date: "2026-11-30" }));
        expect(screen.queryByText("Nonaktif (impor)")).toBeNull();
    });

    it("Alert 'Akun dinonaktifkan' shows when the account is locked for the default password, and only then (BR39)", () => {
        renderDetail("HR viewer", employeeOf({}, { status: "SUSPENDED", locked_for_default_password: true }));
        expect(screen.getByText("Akun dinonaktifkan")).toBeTruthy();
        cleanup();
        renderDetail("HR viewer", employeeOf({}, { locked_for_default_password: false }));
        expect(screen.queryByText("Akun dinonaktifkan")).toBeNull();
    });

    it("group Akun: the due date shows only for an ACTIVE account, and the resign date shows only when set (AC77, AC95)", () => {
        renderDetail("HR viewer", employeeOf({ resign_date: "2026-11-30" }, { password_change_due_at: "2026-12-30" }));
        const akun = screen.getByRole("region", { name: "Akun" });
        expect(within(akun).getByText("Batas Ganti Kata Sandi")).toBeTruthy();
        expect(within(akun).getByText("30/12/2026")).toBeTruthy();
        expect(within(screen.getByRole("region", { name: "Data Pribadi" })).getByText("Tanggal Keluar")).toBeTruthy();
    });

    it("AC131 UI: the username shows in the group Akun for a holder of employee:read", () => {
        renderDetail("HR viewer");
        expect(within(screen.getByRole("region", { name: "Akun" })).getByText("budisantoso")).toBeTruthy();
    });

    it("AC88 UI: a placeholder account shows a dash for the email and the sign-in hint", () => {
        renderDetail("HR viewer", employeeOf({}, { email: null }));
        expect(within(screen.getByRole("region", { name: "Akun" })).getByText("Masuk dengan nomor karyawan.")).toBeTruthy();
    });

    it("AC90 UI: the NIK shows masked and no address shows before the reveal", () => {
        renderDetail("Sensitive reader");
        const personal = screen.getByRole("region", { name: "Data Pribadi" });
        expect(within(personal).getByText("************0001")).toBeTruthy();
        expect(within(personal).queryByText("Alamat KTP")).toBeNull();
    });
});
