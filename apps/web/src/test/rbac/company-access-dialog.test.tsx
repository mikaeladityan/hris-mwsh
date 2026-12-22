/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";

// The multi-select (cmdk) observes its list size and scrolls items into view.
class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverMock;
Element.prototype.scrollIntoView ??= () => undefined;

const hooks = vi.hoisted(() => ({
    companies: { data: undefined as unknown, isLoading: false, error: null as unknown, refetch: vi.fn() },
    replace: { mutateAsync: vi.fn(), isPending: false },
    resetKey: vi.fn(),
}));

vi.mock("@/features/rbac/account/use.account", () => ({
    useAccountCompanies: () => hooks.companies,
    useFormAccountCompanies: () => ({ replaceCompanies: hooks.replace, resetKey: hooks.resetKey }),
}));

import { CompanyAccessDialog } from "@/features/rbac/role/components/company-access-dialog";

const ACCOUNT = { id: "11111111-1111-4111-8111-111111111111", name: "Budi Santoso" };
const COMPANY_A = "33333333-3333-4333-8333-333333333333";
const COMPANY_B = "44444444-4444-4444-8444-444444444444";
const LOADED = {
    company_ids: [COMPANY_A],
    has_all_companies: false,
    companies: [
        { id: COMPANY_A, code: "C-01", legal_name: "Perusahaan Satu", active: true },
        { id: COMPANY_B, code: "C-02", legal_name: "Perusahaan Dua", active: true },
    ],
};

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });

function renderDialog(onClose = vi.fn()) {
    const store = createStore();
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <CompanyAccessDialog account={ACCOUNT} open onClose={onClose} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onClose };
}

beforeEach(() => {
    hooks.companies.data = LOADED;
    hooks.companies.isLoading = false;
    hooks.companies.error = null;
    hooks.replace.mutateAsync.mockResolvedValue(LOADED);
});
afterEach(() => vi.clearAllMocks());

describe("CompanyAccessDialog (AC38)", () => {
    it("shows the account name in the title and the current companies selected", async () => {
        renderDialog();

        expect(screen.getByRole("dialog", { name: "Akses Perusahaan — Budi Santoso" })).toBeTruthy();
        expect(await screen.findByText("C-01 · Perusahaan Satu")).toBeTruthy();
        expect(screen.queryByText("Jabatan ini punya akses semua perusahaan")).toBeNull();
    });

    it("saves company_ids and closes (AC38)", async () => {
        const { onClose } = renderDialog();

        fireEvent.click(await screen.findByRole("combobox"));
        fireEvent.click(await screen.findByText("C-02 · Perusahaan Dua"));
        // The modal popover hides the footer from the accessibility tree until it closes.
        fireEvent.keyDown(screen.getByRole("combobox"), { key: "Escape" });
        fireEvent.click(await screen.findByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(hooks.replace.mutateAsync.mock.calls).toEqual([[{ id: ACCOUNT.id, company_ids: [COMPANY_A, COMPANY_B] }]]);
    });

    it("renews the idempotency key when the dialog opens", () => {
        renderDialog();

        expect(hooks.resetKey).toHaveBeenCalledTimes(1);
    });

    it("shows the info line when the Jabatan holds company:access:all, and the list stays editable", () => {
        hooks.companies.data = { ...LOADED, has_all_companies: true };
        renderDialog();

        expect(screen.getByText("Jabatan ini punya akses semua perusahaan")).toBeTruthy();
        expect(screen.getByRole("combobox").hasAttribute("disabled")).toBe(false);
    });

    it("shows a skeleton while loading and disables Simpan", () => {
        hooks.companies.data = undefined;
        hooks.companies.isLoading = true;
        renderDialog();

        expect(screen.getByTestId("company-access-skeleton")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Simpan" }).hasAttribute("disabled")).toBe(true);
    });

    it("shows the empty message when no company exists", () => {
        hooks.companies.data = { company_ids: [], has_all_companies: false, companies: [] };
        renderDialog();

        expect(screen.getByText("Belum ada perusahaan. Tambahkan perusahaan di Pengaturan › Data Master.")).toBeTruthy();
    });

    it("shows the load error with Coba Lagi and does not offer Simpan as an empty replace", () => {
        hooks.companies.data = undefined;
        hooks.companies.error = new ApiClientError(500, "boom");
        renderDialog();

        expect(screen.getByText("Akses perusahaan gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.companies.refetch).toHaveBeenCalledTimes(1);
        expect(screen.getByRole("button", { name: "Simpan" }).hasAttribute("disabled")).toBe(true);
    });

    it("closes with a toast on a 403 when it opens", async () => {
        hooks.companies.data = undefined;
        hooks.companies.error = new ApiClientError(403, "Permission required");
        const { store, onClose } = renderDialog();

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(store.get(errorAtom).message).toBe("Anda tidak punya akses untuk mengatur akses perusahaan.");
    });

    it("shows the uncertain outcome after a lost answer, freezes the field, and resends the same body (DS-M07)", async () => {
        const invalidate = vi.spyOn(queryClient, "invalidateQueries");
        hooks.replace.mutateAsync.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        const { onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
        expect(screen.getByRole("combobox").matches(":disabled")).toBe(true);
        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ["rbac.account"], type: "all" });
        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(hooks.replace.mutateAsync.mock.calls[1]).toEqual(hooks.replace.mutateAsync.mock.calls[0]);
    });

    it("asks before it closes while the outcome is uncertain", async () => {
        hooks.replace.mutateAsync.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        const { onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Status penyimpanan belum pasti");
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));

        expect(await screen.findByText("Tutup tanpa memastikan status?")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("closes with a toast on a 403 when it saves", async () => {
        hooks.replace.mutateAsync.mockRejectedValue(new ApiClientError(403, "Permission required"));
        const { store, onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(store.get(errorAtom).message).toBe("Anda tidak punya akses untuk mengatur akses perusahaan.");
    });

    it("shows a 404 as a toast and stays open", async () => {
        hooks.replace.mutateAsync.mockRejectedValue(new ApiClientError(404, "Company not found"));
        const { store, onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Perusahaan tidak ditemukan atau di luar akses Anda."));
        expect(onClose).not.toHaveBeenCalled();
    });

    it("maps a 422 detail onto the company_ids field", async () => {
        hooks.replace.mutateAsync.mockRejectedValue(
            new ApiClientError(422, "Invalid", { details: [{ path: ["company_ids"], message: "Maksimal 100 perusahaan" }] }),
        );
        const { onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Maksimal 100 perusahaan")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });
});
