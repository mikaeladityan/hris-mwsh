/** @vitest-environment jsdom */
// T46: the r2 elements of /employee/$id (employee/ui.md): the group "Akun" (username, placeholder email, "Isi Email"),
// the dialog "Isi Email" (BR56), and the edit panel with the personal and the sensitive fields (BR44, BR49).
// Real components and hooks; the fake is the service module only.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { notificationAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({ setAccountEmail: vi.fn(), sensitive: vi.fn(), update: vi.fn(), reactivateAccount: vi.fn() }));

vi.mock("@/features/employee/employee.service", () => ({
    setAccountEmail: mocks.setAccountEmail,
    sensitive: mocks.sensitive,
    update: mocks.update,
    reactivateAccount: mocks.reactivateAccount,
}));

import { AccountEmailDialog } from "@/features/employee/components/account-email-dialog";
import { AccountGroup } from "@/features/employee/components/employee-personal-fields";
import { EmployeeEditPanel } from "@/features/employee/components/employee-edit-panel";

// reason: the fakes hold only the fields the components read; the rest of the DTO is irrelevant here.
const employee = (account: Record<string, unknown> | null = {}, overrides: Partial<ResponseEmployeeDTO> = {}): ResponseEmployeeDTO =>
    ({
        id: "emp-1",
        employee_number: "EMP-0001",
        full_name: "Budi Santoso",
        status: "ACTIVE",
        updated_at: "2026-12-23T01:00:00Z",
        preferred_name: null,
        birth_date: null,
        gender: null,
        phone: null,
        personal_email: null,
        birth_place: null,
        religion: null,
        marital_status: null,
        blood_type: null,
        grade: null,
        employee_class: null,
        job_level: null,
        account: account && { id: "acc-1", email: "budi@example.test", username: "budi.santoso", status: "ACTIVE", ...account },
        ...overrides,
    }) as unknown as ResponseEmployeeDTO;

const MANAGE = [PERMISSIONS.employee.read, PERMISSIONS.employee.manage];
// The dialog title "Isi Email" also labels the dialog, so the field is picked by its tag.
const emailField = () => screen.getByLabelText(/Email/, { selector: "input" });

let store = createStore();
function renderWith(ui: React.ReactNode, permissions: string[] = MANAGE, userId = "me") {
    store = createStore();
    store.set(currentUserAtom, { id: userId, email: "me@example.test", status: "ACTIVE", role: "hr", permissions, profile: { first_name: "Me", last_name: null, photo: null } });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>{ui}</JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    vi.clearAllMocks();
    mocks.setAccountEmail.mockResolvedValue({});
    mocks.update.mockResolvedValue({});
    mocks.sensitive.mockResolvedValue({ nik: "3201010101010001", address_id_card: "Jl. KTP 1", address_residential: "Jl. Rumah 2" });
});
afterEach(cleanup);

describe("AccountGroup: username and placeholder email", () => {
    it("AC131 UI: shows the username and its helper text", () => {
        renderWith(<AccountGroup employee={employee()} />);
        expect(screen.getByText("Username")).toBeTruthy();
        expect(screen.getByText("budi.santoso")).toBeTruthy();
        expect(screen.getByText("Dibuat otomatis dari nama.")).toBeTruthy();
    });

    it("AC88 UI: a placeholder account shows no email, only a dash and the helper to sign in with the employee number", () => {
        renderWith(<AccountGroup employee={employee({ email: null })} />);
        expect(screen.getByText("Masuk dengan nomor karyawan.")).toBeTruthy();
        expect(screen.queryByText(/no-email\.invalid/)).toBeNull();
    });

    it("AC119 UI: the button 'Isi Email' shows for a placeholder account and a holder of employee:manage", () => {
        renderWith(<AccountGroup employee={employee({ email: null })} />);
        expect(screen.getByRole("button", { name: "Isi Email" })).toBeTruthy();
    });

    it("AC119 UI: no 'Isi Email' for a real email, for the own employee, or without employee:manage", () => {
        renderWith(<AccountGroup employee={employee()} />);
        expect(screen.queryByRole("button", { name: "Isi Email" })).toBeNull();
        cleanup();
        renderWith(<AccountGroup employee={employee({ email: null })} />, MANAGE, "acc-1");
        expect(screen.queryByRole("button", { name: "Isi Email" })).toBeNull();
        cleanup();
        renderWith(<AccountGroup employee={employee({ email: null })} />, [PERMISSIONS.employee.read]);
        expect(screen.queryByRole("button", { name: "Isi Email" })).toBeNull();
    });
});

describe("AccountGroup: Ubah Username (r3, AC130 UI)", () => {
    const HR = [PERMISSIONS.employee.read, PERMISSIONS.user.update];

    it("shows for a holder of user:update on another employee and opens the dialog with the current username", () => {
        renderWith(<AccountGroup employee={employee()} />, HR);
        fireEvent.click(screen.getByRole("button", { name: "Ubah Username" }));
        expect((screen.getByLabelText(/Username/, { selector: "input" }) as HTMLInputElement).value).toBe("budi.santoso");
    });

    it("is hidden without user:update, for the own employee, and for an employee without an account", () => {
        renderWith(<AccountGroup employee={employee()} />, MANAGE);
        expect(screen.queryByRole("button", { name: "Ubah Username" })).toBeNull();
        cleanup();
        renderWith(<AccountGroup employee={employee()} />, HR, "acc-1");
        expect(screen.queryByRole("button", { name: "Ubah Username" })).toBeNull();
        cleanup();
        renderWith(<AccountGroup employee={employee(null)} />, HR);
        expect(screen.queryByRole("button", { name: "Ubah Username" })).toBeNull();
    });
});

describe("AccountEmailDialog (BR56)", () => {
    const openDialog = () => renderWith(<AccountEmailDialog employee={employee({ email: null })} open onClose={vi.fn()} />);

    it("AC119 UI: Simpan sends the email once, closes, and sets the toast", async () => {
        const onClose = vi.fn();
        renderWith(<AccountEmailDialog employee={employee({ email: null })} open onClose={onClose} />);
        fireEvent.change(emailField(), { target: { value: "budi@example.com" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.setAccountEmail.mock.calls).toEqual([["emp-1", { email: "budi@example.com" }]]));
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(store.get(notificationAtom)?.message).toBe("Email akun disimpan; karyawan harus masuk ulang");
    });

    it("AC120 UI: a 409 shows 'Email sudah dipakai.' on the field and keeps the dialog open", async () => {
        mocks.setAccountEmail.mockRejectedValue(new ApiClientError(409, "Conflict"));
        openDialog();
        fireEvent.change(emailField(), { target: { value: "budi@example.com" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Email sudah dipakai.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
    });

    it("AC120 UI: a 422 shows 'Email tidak valid.' on the field", async () => {
        mocks.setAccountEmail.mockRejectedValue(new ApiClientError(422, "Unprocessable"));
        openDialog();
        fireEvent.change(emailField(), { target: { value: "budi@no-email.invalid" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Email tidak valid.")).toBeTruthy();
    });

    it("a bad shape stops in the browser and sends nothing", async () => {
        openDialog();
        fireEvent.change(emailField(), { target: { value: "budi" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("Email tidak valid")).toBeTruthy();
        expect(mocks.setAccountEmail).not.toHaveBeenCalled();
    });
});

describe("EmployeeEditPanel: sensitive fields (BR44)", () => {
    const BOTH = [...MANAGE, PERMISSIONS.employee.sensitiveRead];

    it("AC91 UI: without employee:sensitive:read the panel shows no NIK or address field and never calls the reveal", () => {
        renderWith(<EmployeeEditPanel employee={employee()} open onClose={vi.fn()} />);
        expect(screen.queryByLabelText("NIK")).toBeNull();
        expect(screen.queryByLabelText("Alamat KTP")).toBeNull();
        expect(mocks.sensitive).not.toHaveBeenCalled();
    });

    it("AC90 UI: with both keys the fields load through the reveal first and an edit sends only the changed field", async () => {
        renderWith(<EmployeeEditPanel employee={employee()} open onClose={vi.fn()} />, BOTH);
        await waitFor(() => expect((screen.getByLabelText("NIK") as HTMLInputElement).value).toBe("3201010101010001"));
        expect((screen.getByLabelText("Alamat KTP") as HTMLTextAreaElement).value).toBe("Jl. KTP 1");
        fireEvent.change(screen.getByLabelText("NIK"), { target: { value: "3201010101010002" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.update.mock.calls).toEqual([["emp-1", { nik: "3201010101010002" }]]));
    });

    it("a NIK that is not 16 digits stops in the browser", async () => {
        renderWith(<EmployeeEditPanel employee={employee()} open onClose={vi.fn()} />, BOTH);
        await waitFor(() => expect((screen.getByLabelText("NIK") as HTMLInputElement).value).toBe("3201010101010001"));
        fireEvent.change(screen.getByLabelText("NIK"), { target: { value: "123" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        expect(await screen.findByText("NIK harus 16 digit angka")).toBeTruthy();
        expect(mocks.update).not.toHaveBeenCalled();
    });

    it("the new personal fields show and a changed one is sent", async () => {
        renderWith(<EmployeeEditPanel employee={employee()} open onClose={vi.fn()} />);
        fireEvent.change(screen.getByLabelText("Tempat Lahir"), { target: { value: "Bandung" } });
        fireEvent.change(screen.getByLabelText("Grade"), { target: { value: "G3" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(mocks.update.mock.calls).toEqual([["emp-1", { birth_place: "Bandung", grade: "G3" }]]));
    });
});
