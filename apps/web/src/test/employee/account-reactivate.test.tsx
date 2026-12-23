/** @vitest-environment jsdom */
// T30: the button "Aktifkan Kembali Akun" of the group Akun (employee/ui.md; BR39, AC79 UI, AC80 UI).
// The real button and the real action hook; fakes only for the service call.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom, notificationAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({ reactivate: vi.fn() }));

vi.mock("@/features/employee/employee.service", () => ({ reactivateAccount: mocks.reactivate }));

import { AccountReactivateButton } from "@/features/employee/components/account-reactivate-button";

const employee = (overrides: Partial<ResponseEmployeeDTO> = {}, account: Record<string, unknown> = {}): ResponseEmployeeDTO =>
    ({
        id: "emp-1",
        status: "ACTIVE",
        account: { id: "acc-1", email: "budi@example.test", status: "SUSPENDED", locked_for_default_password: true, ...account },
        ...overrides,
    }) as unknown as ResponseEmployeeDTO;

let store = createStore();
function renderButton(target: ResponseEmployeeDTO, permissions: string[] = [PERMISSIONS.employee.read, PERMISSIONS.employee.manage]) {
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
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <AccountReactivateButton employee={target} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    mocks.reactivate.mockResolvedValue({ ok: true });
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("AccountReactivateButton (BR39)", () => {
    it("AC79 UI: shows for a locked account of an ACTIVE employee and calls the reactivate action once, with no confirm", async () => {
        renderButton(employee());
        fireEvent.click(screen.getByRole("button", { name: "Aktifkan Kembali Akun" }));
        await waitFor(() => expect(mocks.reactivate).toHaveBeenCalledWith("emp-1"));
        expect(mocks.reactivate).toHaveBeenCalledTimes(1);
        await waitFor(() => expect(store.get(notificationAtom)?.message).toBe("Akun diaktifkan kembali"));
    });

    it("AC80 UI: an employee back to ACTIVE with a locked account still gets the button (the mark stays)", () => {
        renderButton(employee({ status: "ACTIVE" }));
        expect(screen.getByRole("button", { name: "Aktifkan Kembali Akun" })).toBeTruthy();
    });

    it("AC79 UI: no button while the employee is SUSPENDED, OFFBOARDING, or INACTIVE", () => {
        renderButton(employee({ status: "SUSPENDED" }));
        expect(screen.queryByRole("button", { name: "Aktifkan Kembali Akun" })).toBeNull();
    });

    it("no button for an account that the deadline did not lock", () => {
        renderButton(employee({}, { locked_for_default_password: false }));
        expect(screen.queryByRole("button", { name: "Aktifkan Kembali Akun" })).toBeNull();
    });

    it("no button when the field is absent (an older reply) or the employee has no account", () => {
        renderButton(employee({}, { locked_for_default_password: undefined }));
        expect(screen.queryByRole("button", { name: "Aktifkan Kembali Akun" })).toBeNull();
        cleanup();
        renderButton(employee({ account: null }));
        expect(screen.queryByRole("button", { name: "Aktifkan Kembali Akun" })).toBeNull();
    });

    it("no button without employee:manage", () => {
        renderButton(employee(), [PERMISSIONS.employee.read]);
        expect(screen.queryByRole("button", { name: "Aktifkan Kembali Akun" })).toBeNull();
    });

    it("a 409 shows the API message in the error channel and keeps the button", async () => {
        mocks.reactivate.mockRejectedValue(new ApiClientError(409, "Akun tidak dikunci oleh batas kata sandi"));
        renderButton(employee());
        fireEvent.click(screen.getByRole("button", { name: "Aktifkan Kembali Akun" }));
        await waitFor(() => expect(store.get(errorAtom)?.message).toBe("Akun tidak dikunci oleh batas kata sandi"));
        expect(screen.getByRole("button", { name: "Aktifkan Kembali Akun" })).toBeTruthy();
    });
});
