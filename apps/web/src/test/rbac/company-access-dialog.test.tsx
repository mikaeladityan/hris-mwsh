/** @vitest-environment jsdom */
import { useState } from "react";
import { QueryClient, QueryClientProvider, QueryObserver, onlineManager } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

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
}));

// The read is a fake; the write hook is the real one, on a faked service (FS12).
vi.mock("@/features/rbac/account/use.account", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/rbac/account/use.account")>()),
    useAccountCompanies: () => hooks.companies,
}));
vi.mock("@/features/rbac/account/account.service", () => ({
    list: vi.fn(),
    assignRole: vi.fn(),
    companies: vi.fn(),
    replaceCompanies: vi.fn(),
}));

import { CompanyAccessDialog } from "@/features/rbac/role/components/company-access-dialog";
import { useCompanyAccessSlot } from "@/features/rbac/account/use.account";
import * as accountService from "@/features/rbac/account/account.service";
import { RBAC_KEYS } from "@/features/rbac/rbac-keys";

const replace = () => vi.mocked(accountService.replaceCompanies);
const KEY = expect.stringMatching(/^[0-9a-f-]{36}$/);
const LOST = () => new ApiOutcomeUnknownError("network", new Error("offline"));

const ACCOUNT = { id: "11111111-1111-4111-8111-111111111111", name: "Budi Santoso" };
const OTHER = { id: "55555555-5555-4555-8555-555555555555", name: "Sari Dewi" };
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

/** The section that owns the slot and mounts the dialog per open, as `RoleAccountSection` does. */
function Section({ onClose }: { onClose: () => void }) {
    const slot = useCompanyAccessSlot();
    const [account, setAccount] = useState<typeof ACCOUNT | null>(ACCOUNT);
    return (
        <>
            <button type="button" onClick={() => setAccount(ACCOUNT)}>Buka Budi</button>
            <button type="button" onClick={() => setAccount(OTHER)}>Buka Sari</button>
            {account && (
                <CompanyAccessDialog
                    account={account}
                    open
                    slot={slot}
                    onClose={() => {
                        setAccount(null);
                        onClose();
                    }}
                />
            )}
        </>
    );
}

function renderDialog(onClose = vi.fn()) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor", email: "admin@example.test", status: "ACTIVE", role: "produksi-manager",
        permissions: [], is_system: false, profile: { first_name: "Admin", last_name: null, photo: null },
    });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <Section onClose={onClose} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onClose };
}

beforeEach(() => {
    hooks.companies.data = LOADED;
    hooks.companies.isLoading = false;
    hooks.companies.error = null;
    replace().mockReset();
    replace().mockResolvedValue(LOADED);
});
afterEach(() => {
    vi.clearAllMocks();
    onlineManager.setOnline(true);
});

describe("CompanyAccessDialog (AC38)", () => {
    it("shows the account name in the title and the current companies selected", async () => {
        renderDialog();

        expect(screen.getByRole("dialog", { name: "Akses Perusahaan — Budi Santoso" })).toBeTruthy();
        expect(await screen.findByText("C-01 · Perusahaan Satu")).toBeTruthy();
        expect(screen.queryByText("Jabatan ini punya akses semua perusahaan")).toBeNull();
    });

    it("saves company_ids with an idempotency key and closes (AC38)", async () => {
        const { onClose, store } = renderDialog();

        fireEvent.click(await screen.findByRole("combobox"));
        fireEvent.click(await screen.findByText("C-02 · Perusahaan Dua"));
        // The modal popover hides the footer from the accessibility tree until it closes.
        fireEvent.keyDown(screen.getByRole("combobox"), { key: "Escape" });
        fireEvent.click(await screen.findByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(replace().mock.calls).toEqual([[ACCOUNT.id, { company_ids: [COMPANY_A, COMPANY_B], idempotency_key: KEY }]]);
        expect(store.get(notificationAtom).message).toBe("Akses perusahaan disimpan");
    });

    it.each([
        ["fails", false],
        ["stays paused", true],
    ])("closes the dialog and hands the saved-but-stale notice to the page when the refresh %s", async (_label, paused) => {
        const queryKey = [...RBAC_KEYS.account, "actor", "list"];
        let failRead = false;
        // A mounted read of the page: its observer makes the query active, so the refresh targets it.
        const observer = new QueryObserver(queryClient, {
            queryKey,
            queryFn: async () => {
                if (failRead) throw new Error("read failed");
                return "old";
            },
        });
        const unsubscribe = observer.subscribe(() => undefined);
        await waitFor(() => expect(observer.getCurrentResult().data).toBe("old"));
        failRead = !paused;
        replace().mockImplementationOnce(async () => {
            if (paused) onlineManager.setOnline(false);
            return LOADED;
        });
        const { onClose, store } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(store.get(notificationAtom).message).toMatch(/Tersimpan, tetapi data terbaru gagal dimuat/));
        expect(store.get(errorAtom).message).toBeFalsy();
        if (paused) expect(queryClient.getQueryState(queryKey)?.fetchStatus).toBe("paused");
        unsubscribe();
        queryClient.clear();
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

        expect(screen.getByText("Belum ada perusahaan. Tambahkan perusahaan di Data Master › Perusahaan & Lokasi.")).toBeTruthy();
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

    it("closes with a toast on a 403 when it saves", async () => {
        // A confirmed rejection carries the API body: a 4xx without a body is uncertain (FS12).
        replace().mockRejectedValue(new ApiClientError(403, "Permission required", { code: "FORBIDDEN" }));
        const { store, onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(store.get(errorAtom).message).toBe("Anda tidak punya akses untuk mengatur akses perusahaan.");
    });

    it("shows a 404 as a toast and stays open", async () => {
        replace().mockRejectedValue(new ApiClientError(404, "Company not found", { code: "NOT_FOUND" }));
        const { store, onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Perusahaan tidak ditemukan atau di luar akses Anda."));
        expect(onClose).not.toHaveBeenCalled();
    });

    it("maps a 422 detail onto the company_ids field and unlocks the form", async () => {
        replace().mockRejectedValue(
            new ApiClientError(422, "Invalid", { details: [{ path: ["company_ids"], message: "Maksimal 100 perusahaan" }] }),
        );
        const { onClose } = renderDialog();

        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        expect(await screen.findByText("Maksimal 100 perusahaan")).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
        expect(screen.queryByText("Status penyimpanan belum pasti")).toBeNull();
    });
});

describe("CompanyAccessDialog: uncertain outcome (DS-M07, FS12)", () => {
    const loseTheAnswer = async () => {
        replace().mockRejectedValueOnce(LOST());
        const view = renderDialog();
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Status penyimpanan belum pasti");
        return view;
    };
    const question = () => screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" });

    it("shows the notice, freezes the field, and resends the same request with Kirim Ulang", async () => {
        const { onClose } = await loseTheAnswer();
        expect(onClose).not.toHaveBeenCalled();
        expect(screen.getByRole("combobox").matches(":disabled")).toBe(true);

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(replace()).toHaveBeenCalledTimes(2);
        expect(replace().mock.calls[1]).toEqual(replace().mock.calls[0]);
    });

    it("offers Periksa Data: it reads the data and keeps the attempt", async () => {
        const { store } = await loseTheAnswer();

        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));

        await waitFor(() => expect(store.get(notificationAtom).title).toBe("Periksa Data"));
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });

    it("keeps the uncertain state when the resend is rejected with a generic 422", async () => {
        await loseTheAnswer();
        replace().mockRejectedValueOnce(new ApiClientError(422, "Invalid", { code: "VALIDATION_ERROR" }));

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(replace()).toHaveBeenCalledTimes(2));
        expect(await screen.findByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
        expect(screen.getByText("Status penyimpanan belum pasti")).toBeTruthy();
    });

    it("asks the question for Escape and keeps the dialog and its attempt", async () => {
        const { onClose } = await loseTheAnswer();

        fireEvent.keyDown(screen.getByRole("dialog", { name: "Akses Perusahaan — Budi Santoso" }), { key: "Escape", code: "Escape" });

        expect(await question()).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
        expect(screen.getByRole("button", { name: "Kirim Ulang", hidden: true })).toBeTruthy();
    });

    it("asks the question for a click outside the dialog", async () => {
        const { onClose } = await loseTheAnswer();

        fireEvent.pointerDown(document.body);
        fireEvent.click(document.body);

        expect(await question()).toBeTruthy();
        expect(onClose).not.toHaveBeenCalled();
    });

    it("asks the question for Batal, and keeps the attempt when the question is cancelled", async () => {
        const { onClose } = await loseTheAnswer();

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        fireEvent.click(within(await question()).getByRole("button", { name: "Batal" }));

        await waitFor(() => expect(screen.queryByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeNull());
        expect(onClose).not.toHaveBeenCalled();
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });

    it("keeps the attempt in the section after the question is confirmed, and shows it again on the next open", async () => {
        const { onClose } = await loseTheAnswer();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        fireEvent.click(within(await question()).getByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(screen.queryByRole("dialog")).toBeNull();

        fireEvent.click(screen.getByRole("button", { name: "Buka Budi" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(screen.getByRole("combobox").matches(":disabled")).toBe(true);
        expect(replace()).toHaveBeenCalledTimes(1);
    });

    it("locks the dialog of another account while the attempt waits, and sends nothing", async () => {
        await loseTheAnswer();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        fireEvent.click(within(await question()).getByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

        fireEvent.click(screen.getByRole("button", { name: "Buka Sari" }));

        expect(await screen.findByText("Perubahan lain belum pasti")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Simpan" }).hasAttribute("disabled")).toBe(true);
        expect(replace()).toHaveBeenCalledTimes(1);
    });
});
