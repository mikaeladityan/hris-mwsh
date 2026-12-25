/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

// The two services are the only fakes: the real hooks, the real query factories, and the real form run.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useBlocker: () => ({ status: "idle", proceed: vi.fn(), reset: vi.fn() }),
}));
vi.mock("@/features/user/user.service", () => ({
    list: vi.fn(),
    detail: vi.fn(),
    create: vi.fn(),
    listRoleOptions: vi.fn(),
}));
vi.mock("@/features/settings/lookup/lookup.service", () => ({
    companies: vi.fn(),
    locations: vi.fn(),
    referenceItems: vi.fn(),
}));

import { CreateUserDialog } from "@/features/user/components/dialogs/create";
import * as lookupService from "@/features/settings/lookup/lookup.service";
import * as userService from "@/features/user/user.service";

const ROLE_ID = "00000000-0000-4000-8000-000000000002";
const COMPANY_A = "00000000-0000-4000-8000-0000000000c1";
const COMPANY_B = "00000000-0000-4000-8000-0000000000c2";
const A = { id: COMPANY_A, code: "MWS", name: "PT Mandalika Wangi Sejahtera", active: true };
const B = { id: COMPANY_B, code: "MPF", name: "PT Mandalika Perfume", active: true };
const LABEL_A = "MWS · PT Mandalika Wangi Sejahtera";
const GROUP_HINT = "Kosong berarti akun belum punya perusahaan.";
const NO_COMPANY = "Anda belum punya perusahaan. Hubungi administrator grup.";

const lookupPage = (items: (typeof A)[]) => ({ items, total: items.length, page: 1, take: 20, query: {} }) as never;

beforeAll(() => {
    // cmdk scrolls the active option into view; jsdom has no scrollIntoView or ResizeObserver.
    Element.prototype.scrollIntoView = vi.fn();
    vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
});

beforeEach(() => {
    vi.mocked(userService.listRoleOptions).mockResolvedValue([
        { id: ROLE_ID, slug: "produksi-staff", name: "Produksi · Staff", is_system: false },
    ]);
});

afterEach(() => {
    cleanup();
    vi.resetAllMocks();
});

function renderPanel(permissions: PermissionKey[], onClose = vi.fn()) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "manager",
        permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <CreateUserDialog open onClose={onClose} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
    return { store, onClose };
}

/** Email, Password, Nama Depan, and Jabatan. The Perusahaan field stays as the screen set it. */
async function fillAccount() {
    fireEvent.change(screen.getByLabelText(/^Email/), { target: { value: "budi@example.test" } });
    fireEvent.change(screen.getByLabelText(/^Password/), { target: { value: "Passw0rd!x" } });
    fireEvent.change(screen.getByLabelText(/^Nama Depan/), { target: { value: "Budi" } });
    fireEvent.click(screen.getAllByRole("combobox")[0]);
    fireEvent.click(await screen.findByRole("option", { name: /Produksi · Staff/ }));
}

const submit = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
const COMPANY_ADMIN: PermissionKey[] = [PERMISSIONS.user.create];
const GROUP_ADMIN: PermissionKey[] = [PERMISSIONS.user.create, PERMISSIONS.company.accessAll];

describe("create panel (DS-F04, D-5)", () => {
    it("opens as a side panel titled Tambah User with the six fields of ui.md in order", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A]));
        renderPanel(COMPANY_ADMIN);

        const panel = screen.getByRole("dialog");
        expect(panel.getAttribute("data-slot")).toBe("sheet-content");
        expect(screen.getByRole("heading", { name: "Tambah User" })).toBeTruthy();
        const labels = Array.from(panel.querySelectorAll("label")).map((node) => node.textContent?.replace("*", "").trim());
        expect(labels).toEqual(["Email", "Password", "Jabatan", "Nama Depan", "Nama Belakang", "Perusahaan"]);
        expect(screen.getByRole("button", { name: "Buat Password" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Batal" })).toBeTruthy();
        await screen.findByText(LABEL_A);
    });

    it("UA-AC1: shows the help text under the password field that sends a new employee to the link", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A]));
        renderPanel(COMPANY_ADMIN);
        expect(
            screen.getByText("Karyawan baru memakai tautan dari halaman karyawan. Kata sandi ini harus diganti saat masuk pertama."),
        ).toBeTruthy();
        await screen.findByText(LABEL_A);
    });
});

describe("create panel field Perusahaan (AC23, AC7)", () => {
    it("AC23: preselects the only company of the actor", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A]));
        renderPanel(COMPANY_ADMIN);

        expect(await screen.findByText(LABEL_A)).toBeTruthy();
        expect(screen.queryByText(NO_COMPANY)).toBeNull();
    });

    it("AC23: shows the empty-list message and keeps Simpan disabled for an actor with no company", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([]));
        renderPanel(COMPANY_ADMIN);

        expect(await screen.findByText(NO_COMPANY)).toBeTruthy();
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("AC7: sends company_ids of the chosen company with the account", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A]));
        vi.mocked(userService.create).mockResolvedValue({} as never);
        const { onClose } = renderPanel(COMPANY_ADMIN);
        await screen.findByText(LABEL_A);

        await fillAccount();
        submit();

        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(vi.mocked(userService.create).mock.calls).toEqual([
            [{ email: "budi@example.test", password: "Passw0rd!x", role_id: ROLE_ID, first_name: "Budi", last_name: undefined, company_ids: [COMPANY_A] }],
        ]);
    });

    it("AC7: refuses an empty list from a company administrator with 'Pilih minimal satu perusahaan' and sends nothing", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A, B]));
        renderPanel(COMPANY_ADMIN);
        await waitFor(() => expect(screen.getAllByRole("combobox")[1]?.hasAttribute("disabled")).toBe(false));

        await fillAccount();
        submit();

        expect(await screen.findByText("Pilih minimal satu perusahaan")).toBeTruthy();
        expect(userService.create).not.toHaveBeenCalled();
    });

    it("AC7: shows the required mark of the field to a non-all actor only (DS-O01)", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A, B]));
        renderPanel(COMPANY_ADMIN);
        await waitFor(() => expect(screen.getAllByRole("combobox")[1]?.hasAttribute("disabled")).toBe(false));

        const label = Array.from(screen.getByRole("dialog").querySelectorAll("label")).find((node) => node.textContent?.startsWith("Perusahaan"));
        expect(label?.textContent).toContain("*");
        expect(screen.queryByText(GROUP_HINT)).toBeNull();
    });

    it("AC8: lets a group administrator save an account with an empty list and shows the hint", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A, B]));
        vi.mocked(userService.create).mockResolvedValue({} as never);
        const { onClose } = renderPanel(GROUP_ADMIN);
        await waitFor(() => expect(screen.getAllByRole("combobox")[1]?.hasAttribute("disabled")).toBe(false));
        expect(screen.getByText(GROUP_HINT)).toBeTruthy();

        await fillAccount();
        submit();

        await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
        expect(vi.mocked(userService.create).mock.calls[0]?.[0].company_ids).toEqual([]);
    });
});

describe("create panel server errors (AC7, ui.md → Server errors)", () => {
    it("AC7: a 404 shows the toast 'Perusahaan tidak ditemukan' and keeps the panel open with the draft", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A]));
        vi.mocked(userService.create).mockRejectedValue(new ApiClientError(404, "Not found"));
        const { store, onClose } = renderPanel(COMPANY_ADMIN);
        await screen.findByText(LABEL_A);

        await fillAccount();
        submit();

        await waitFor(() => expect(store.get(errorAtom).message).toBe("Perusahaan tidak ditemukan"));
        expect(onClose).not.toHaveBeenCalled();
        expect(screen.getByLabelText(/^Email/)).toHaveProperty("value", "budi@example.test");
    });

    it("AC7: a 422 on company_ids shows 'Perusahaan tidak aktif' under the field", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A, B]));
        vi.mocked(userService.create).mockRejectedValue(
            new ApiClientError(422, "Validation failed", { details: [{ path: "company_ids", message: "company is inactive" }] }),
        );
        renderPanel(GROUP_ADMIN);
        await screen.findByText(GROUP_HINT);
        await waitFor(() => expect(screen.getAllByRole("combobox")[1]?.hasAttribute("disabled")).toBe(false));

        await fillAccount();
        fireEvent.click(screen.getAllByRole("combobox")[1]);
        fireEvent.click(await screen.findByRole("option", { name: /MWS/ }));
        // The multi-select stays open after a choice and hides the panel from the accessibility tree: close it first.
        fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
        await screen.findByRole("button", { name: "Simpan" });
        submit();

        expect(await screen.findByText("Perusahaan tidak aktif")).toBeTruthy();
    });
});
