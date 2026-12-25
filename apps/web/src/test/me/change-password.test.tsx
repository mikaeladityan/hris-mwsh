/** @vitest-environment jsdom */
// T37: `/me/change-password` (employee/ui.md; E-AC36, E-AC37, E-AC38). Real hook and component; fakes only below them.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ navigate: vi.fn(), logout: vi.fn(), changePassword: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => mocks.navigate,
}));
vi.mock("@/features/auth/use.auth", () => ({ useActionAuth: () => ({ logout: { mutate: mocks.logout, isPending: false } }) }));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/me/me.service", () => ({ changePassword: mocks.changePassword }));

import { authQueries } from "@/features/auth/auth.queries";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser, ResponseAuthMeDTO } from "@/features/auth/auth.schema";
import { ChangePasswordPage } from "@/features/me/change-password/components/change-password-page";
import { ChangePasswordFormSchema, toChangePasswordRequest } from "@/features/me/change-password/change-password.schema";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

const FLAGGED: AuthUser = {
    id: "acc-1",
    email: "budi@example.test",
    status: "ACTIVE",
    role: "staff",
    permissions: [],
    profile: { first_name: "Budi", last_name: null, photo: null },
    must_change_password: true,
};
const ME: ResponseAuthMeDTO = {
    account: {
        id: "acc-1",
        email: "budi@example.test",
        status: "ACTIVE",
        role: "staff",
        permissions: [],
        profile: { first_name: "Budi", last_name: null, photo: null },
        created_at: "2026-01-01T00:00:00.000Z",
        must_change_password: true,
    },
};

function renderPage(page = <ChangePasswordPage />, user = FLAGGED) {
    const store = createStore();
    store.set(currentUserAtom, user);
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    qc.setQueryData(authQueries.me(null).queryKey, ME);
    const wrapper = ({ children }: { children: ReactNode }) => (
        <JotaiProvider store={store}>
            <QueryClientProvider client={qc}>{children}</QueryClientProvider>
        </JotaiProvider>
    );
    render(page, { wrapper });
    return { store, qc };
}

function fill(current: string, next: string, confirm = next) {
    fireEvent.change(screen.getByLabelText(/Kata Sandi Saat Ini/), { target: { value: current } });
    fireEvent.change(screen.getByLabelText(/^Kata Sandi Baru/), { target: { value: next } });
    fireEvent.change(screen.getByLabelText(/Ulangi Kata Sandi Baru/), { target: { value: confirm } });
}
const submit = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

// Braces: a hook that returns the mock would make Vitest call it as a cleanup function.
beforeEach(() => {
    mocks.changePassword.mockReset();
    mocks.changePassword.mockResolvedValue(undefined);
});
afterEach(() => {
    vi.clearAllMocks();
});

describe("ChangePasswordFormSchema and converter (FF01, FF02)", () => {
    const valid = { current_password: "Default#1", new_password: "Baru#12345", confirm_password: "Baru#12345" };

    it("accepts a matching pair and the converter sends only the two wire fields", () => {
        const parsed = ChangePasswordFormSchema.parse(valid);
        expect(toChangePasswordRequest(parsed)).toEqual({ current_password: "Default#1", new_password: "Baru#12345" });
    });

    it("puts a mismatch on the confirm field with an Indonesian message", () => {
        const result = ChangePasswordFormSchema.safeParse({ ...valid, confirm_password: "lain" });
        expect(result.success).toBe(false);
        if (!result.success) {
            const issue = result.error.issues.find((i) => i.path[0] === "confirm_password");
            expect(issue?.message).toBe("Kata sandi baru tidak sama");
        }
    });

    it("keeps the contract limits: new password 8 to 128 characters", () => {
        expect(ChangePasswordFormSchema.safeParse({ ...valid, new_password: "pendek1", confirm_password: "pendek1" }).success).toBe(false);
        const long = "a".repeat(129);
        expect(ChangePasswordFormSchema.safeParse({ ...valid, new_password: long, confirm_password: long }).success).toBe(false);
    });
});

describe("ChangePasswordPage (E-AC36 UI side)", () => {
    it("in the employee shell it leaves the title to the page head, and offers Keluar only to a locked account", () => {
        renderPage(<ChangePasswordPage compact />);
        expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
        expect(screen.getByRole("button", { name: "Keluar" })).toBeTruthy();
        cleanup();
        renderPage(<ChangePasswordPage compact />, { ...FLAGGED, must_change_password: false });
        expect(screen.queryByRole("button", { name: "Keluar" })).toBeNull();
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
    });

    it("shows one h1, the three fields, Simpan as the primary action, and Keluar", () => {
        renderPage();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Ganti Kata Sandi"]);
        expect(screen.getByLabelText(/Kata Sandi Saat Ini/)).toBeTruthy();
        expect(screen.getByLabelText(/^Kata Sandi Baru/)).toBeTruthy();
        expect(screen.getByLabelText(/Ulangi Kata Sandi Baru/)).toBeTruthy();
        expect(screen.getByRole("button", { name: "Simpan" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Keluar" })).toBeTruthy();
    });

    it("tells a flagged account why it is here", () => {
        renderPage();
        expect(screen.getByRole("alert").textContent).toContain("kata sandi default");
    });

    it("Keluar logs out", () => {
        renderPage();
        fireEvent.click(screen.getByRole("button", { name: "Keluar" }));
        expect(mocks.logout).toHaveBeenCalledTimes(1);
    });
});

describe("a valid change (E-AC37 UI side)", () => {
    it("sends the two wire fields, clears the flag in the store and the cached /me, and goes home", async () => {
        const { store, qc } = renderPage();
        fill("Default#1", "Baru#12345");
        submit();

        await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/" }));
        expect(mocks.changePassword.mock.calls).toEqual([[{ current_password: "Default#1", new_password: "Baru#12345" }]]);
        expect(store.get(currentUserAtom)?.must_change_password).toBe(false);
        expect(qc.getQueryData<ResponseAuthMeDTO>(authQueries.me(null).queryKey)?.account.must_change_password).toBe(false);
        expect(store.get(notificationAtom).title).toBe("Ganti Kata Sandi");
    });

    it("does not send when the confirm field differs", async () => {
        renderPage();
        fill("Default#1", "Baru#12345", "Beda#12345");
        submit();

        expect(await screen.findByText("Kata sandi baru tidak sama")).toBeTruthy();
        expect(mocks.changePassword).not.toHaveBeenCalled();
    });

    it("disables Simpan and shows Menyimpan... while the request runs", async () => {
        mocks.changePassword.mockReturnValue(new Promise(() => undefined));
        renderPage();
        fill("Default#1", "Baru#12345");
        submit();

        const button = await screen.findByRole("button", { name: "Menyimpan..." });
        expect((button as HTMLButtonElement).disabled).toBe(true);
    });
});

describe("server errors (E-AC38, FF06)", () => {
    it("shows a 422 policy detail on the new password field and keeps the flag and the page", async () => {
        mocks.changePassword.mockRejectedValue(
            new ApiClientError(422, "Validasi gagal", {
                code: "VALIDATION_ERROR",
                details: [{ path: "new_password", message: "Kata sandi baru tidak boleh sama dengan kata sandi default" }],
            }),
        );
        const { store } = renderPage();
        fill("Default#1", "Default#1");
        submit();

        expect(await screen.findByText("Kata sandi baru tidak boleh sama dengan kata sandi default")).toBeTruthy();
        expect(store.get(currentUserAtom)?.must_change_password).toBe(true);
        expect(mocks.navigate).not.toHaveBeenCalled();
    });

    it("shows a wrong current password (401) on the current password field", async () => {
        mocks.changePassword.mockRejectedValue(new ApiClientError(401, "Current password is incorrect"));
        const { store } = renderPage();
        fill("salah", "Baru#12345");
        submit();

        expect(await screen.findByText("Kata sandi saat ini salah. Periksa lalu coba lagi.")).toBeTruthy();
        expect(mocks.navigate).not.toHaveBeenCalled();
        expect(store.get(currentUserAtom)?.must_change_password).toBe(true);
    });

    it("shows another failure as a toast and keeps the form", async () => {
        mocks.changePassword.mockRejectedValue(new ApiClientError(500, "Request gagal (500)"));
        const { store } = renderPage();
        fill("Default#1", "Baru#12345");
        submit();

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Request gagal (500)"));
        expect(mocks.navigate).not.toHaveBeenCalled();
    });
});
