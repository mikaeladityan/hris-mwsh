/** @vitest-environment jsdom */
// T45: Data Master `Jenis Kontrak` (organization/ui.md; O-AC22, O-AC23). The real component, panel, and hooks; fakes
// only for the service calls, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseContractTypeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";

const mocks = vi.hoisted(() => ({
    contractTypes: vi.fn(),
    createContractType: vi.fn(),
    updateContractType: vi.fn(),
    deleteContractType: vi.fn(),
    usePageTitle: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    // The rest props carry the role and handlers that a Radix `asChild` parent injects.
    Link: ({ to, children, ...rest }: { to: string; children: ReactNode }) => createElement("a", { ...rest, href: to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: mocks.usePageTitle }));
vi.mock("@/features/organization/organization.service", () => ({
    contractTypes: mocks.contractTypes,
    createContractType: mocks.createContractType,
    updateContractType: mocks.updateContractType,
    deleteContractType: mocks.deleteContractType,
}));

import { ContractTypeList } from "@/features/organization/components/contract-type-list";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const FIXED: ResponseContractTypeDTO = { id: "t-fixed", name: "PKWT 12 bulan", category: "FIXED_TERM", default_months: 12, active: true };
const PERMANENT: ResponseContractTypeDTO = { id: "t-perm", name: "PKWTT", category: "PERMANENT", default_months: null, active: true };
const OLD: ResponseContractTypeDTO = { id: "t-old", name: "Kontrak Lama", category: "OTHER", default_months: 6, active: false };

const MANAGE = [PERMISSIONS.masterData.manage];
let store = createStore();

function renderList(permissions: string[] = MANAGE) {
    store = createStore();
    store.set(currentUserAtom, {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "admin",
        permissions,
        profile: { first_name: "Me", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <ContractTypeList />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const openRowMenu = (index = 0) => fireEvent.keyDown(screen.getAllByRole("button", { name: "Aksi" })[index]!, { key: "Enter" });
const textbox = (label: RegExp) => screen.getByRole("textbox", { name: label }) as HTMLInputElement;
// The table behind the panel has headers with the same words as the labels: query inside the panel.
const inPanel = () => within(screen.getByRole("dialog"));
const pickCategory = (option: string) => {
    fireEvent.click(screen.getByRole("combobox", { name: /Kategori/ }));
    fireEvent.click(screen.getByText(option, { selector: "span.font-medium" }));
};

beforeEach(() => {
    mocks.contractTypes.mockResolvedValue({ items: [FIXED, PERMANENT, OLD], total: 3, page: 1, take: 100 });
    mocks.createContractType.mockResolvedValue(FIXED);
    mocks.updateContractType.mockResolvedValue(FIXED);
    mocks.deleteContractType.mockResolvedValue(undefined);
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("list (AC22)", () => {
    it("has the group title as the one h1, one primary action, and the rows with name first (DS-F02, DS-G02)", async () => {
        renderList();
        expect(await screen.findByText("PKWT 12 bulan")).toBeTruthy();
        expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Kontrak & Status"]);
        expect(mocks.usePageTitle).toHaveBeenLastCalledWith("Kontrak & Status");
        expect(screen.getByRole("button", { name: /Tambah Jenis Kontrak/ }).className).toContain("bg-primary");
        expect(screen.getAllByRole("columnheader")[0]!.textContent).toMatch(/Nama/);
    });

    it("is the first tab of Kontrak & Status, and has no link to Pengaturan (AC55)", async () => {
        renderList();
        await screen.findByText("PKWT 12 bulan");
        expect(screen.getAllByRole("tab").map((tab) => [tab.textContent, tab.getAttribute("href"), tab.getAttribute("aria-selected")])).toEqual([
            ["Jenis Kontrak", "/master-data/contract-types", "true"],
            ["Alasan Perubahan Status", "/master-data/status-change-reasons", "false"],
        ]);
        expect(screen.queryByRole("link", { name: /Pengaturan/ })).toBeNull();
    });

    it("shows category, default months, and status; an inactive type stays in the list", async () => {
        renderList();
        await screen.findByText("PKWT 12 bulan");
        const rows = screen.getAllByRole("row").slice(1);
        expect(rows).toHaveLength(3);
        expect(within(rows[0]!).getByText("Berbatas waktu")).toBeTruthy();
        expect(within(rows[0]!).getByText("12")).toBeTruthy();
        expect(within(rows[0]!).getByText("Aktif")).toBeTruthy();
        expect(within(rows[1]!).getByText("Tetap")).toBeTruthy();
        expect(within(rows[1]!).getByText("—")).toBeTruthy();
        expect(within(rows[2]!).getByText("Lainnya")).toBeTruthy();
        expect(within(rows[2]!).getByText("Nonaktif")).toBeTruthy();
    });

    // The import entry (organization/ui.md → Import, AC48): a secondary link left of the one primary action (DS-F02).
    it("shows 'Impor CSV' left of the primary action with master-data:manage", async () => {
        renderList();
        await screen.findByText("PKWT 12 bulan");
        const link = screen.getByRole("link", { name: "Impor CSV" });
        expect(link.getAttribute("href")).toBe("/master-data/import/contract-types");
        expect(link.className).not.toContain("bg-primary");
        const add = screen.getByRole("button", { name: /Tambah Jenis Kontrak/ });
        expect(link.compareDocumentPosition(add) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    it("hides 'Impor CSV' without master-data:manage, and a company key alone does not show it", async () => {
        renderList([PERMISSIONS.company.accessAll]);
        await screen.findByText("PKWT 12 bulan");
        expect(screen.queryByRole("link", { name: "Impor CSV" })).toBeNull();
    });

    it("hides the add button and the row menu without master-data:manage", async () => {
        renderList([]);
        await screen.findByText("PKWT 12 bulan");
        expect(screen.queryByRole("button", { name: /Tambah Jenis Kontrak/ })).toBeNull();
        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
    });

    it("shows the empty text and the load error with Coba Lagi", async () => {
        mocks.contractTypes.mockResolvedValue({ items: [], total: 0, page: 1, take: 100 });
        const { unmount } = renderList();
        expect(await screen.findByText("Belum ada jenis kontrak.")).toBeTruthy();
        unmount();
        mocks.contractTypes.mockRejectedValue(new ApiClientError(500, "Gagal", { code: "INTERNAL_SERVER_ERROR" }));
        renderList();
        expect(await screen.findByText("Gagal memuat data jenis kontrak. Silakan coba lagi.")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Coba Lagi" })).toBeTruthy();
    });
});

describe("panel: create (AC22)", () => {
    const openCreate = async () => {
        renderList();
        await screen.findByText("PKWT 12 bulan");
        fireEvent.click(screen.getByRole("button", { name: /Tambah Jenis Kontrak/ }));
        await screen.findByRole("dialog");
    };
    const save = () => fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Simpan" }));

    it("has the fields with required marks and no active switch", async () => {
        await openCreate();
        const labelOf = (text: string) => inPanel().getByText((content, node) => node?.tagName === "LABEL" && content.replace("*", "").trim() === text);
        expect(labelOf("Nama").textContent).toContain("*");
        expect(labelOf("Kategori").textContent).toContain("*");
        expect(labelOf("Lama Default (bulan)").textContent).not.toContain("*");
        expect(inPanel().queryByLabelText("Aktif")).toBeNull();
    });

    it("sends the type and closes the panel", async () => {
        await openCreate();
        fireEvent.change(textbox(/^Nama/), { target: { value: "PKWT 6 bulan" } });
        pickCategory("Berbatas waktu");
        fireEvent.change(inPanel().getByLabelText(/Lama Default/), { target: { value: "6" } });
        save();
        await waitFor(() => expect(mocks.createContractType).toHaveBeenCalledWith({ name: "PKWT 6 bulan", category: "FIXED_TERM", default_months: 6 }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("sends no default months when the box is empty", async () => {
        await openCreate();
        fireEvent.change(textbox(/^Nama/), { target: { value: "PKWTT 2" } });
        pickCategory("Tetap");
        save();
        await waitFor(() => expect(mocks.createContractType).toHaveBeenCalledWith({ name: "PKWTT 2", category: "PERMANENT", default_months: null }));
    });

    it("does not send without a name and names the field", async () => {
        await openCreate();
        pickCategory("Tetap");
        save();
        expect(await screen.findByText("Nama wajib diisi")).toBeTruthy();
        expect(mocks.createContractType).not.toHaveBeenCalled();
    });

    it("shows a 409 duplicate name on the name field, with no toast (O-AC22)", async () => {
        mocks.createContractType.mockRejectedValue(new ApiClientError(409, "Nama jenis kontrak sudah dipakai", { code: "CONTRACT_TYPE_NAME_TAKEN", message: "Nama jenis kontrak sudah dipakai" }));
        await openCreate();
        fireEvent.change(textbox(/^Nama/), { target: { value: "pkwt 12 bulan" } });
        pickCategory("Tetap");
        save();
        expect(await screen.findByText("Nama jenis kontrak sudah dipakai")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
        expect(store.get(errorAtom).message).toBeFalsy();
    });
});

describe("panel: edit (AC22)", () => {
    const openEdit = async () => {
        renderList();
        await screen.findByText("PKWT 12 bulan");
        openRowMenu(0);
        fireEvent.click(await screen.findByRole("menuitem", { name: "Ubah" }));
        await screen.findByRole("dialog");
    };
    const save = () => fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Simpan" }));

    it("shows the stored values and the active switch", async () => {
        await openEdit();
        expect(textbox(/^Nama/).value).toBe("PKWT 12 bulan");
        expect((inPanel().getByLabelText(/Lama Default/) as HTMLInputElement).value).toBe("12");
        expect(inPanel().getByLabelText("Aktif")).toBeTruthy();
    });

    it("sends only the changed field", async () => {
        await openEdit();
        fireEvent.change(textbox(/^Nama/), { target: { value: "PKWT 12 bln" } });
        save();
        await waitFor(() => expect(mocks.updateContractType).toHaveBeenCalledTimes(1));
        const [id, body] = mocks.updateContractType.mock.calls[0]! as [string, Record<string, unknown>];
        expect(id).toBe("t-fixed");
        expect(Object.fromEntries(Object.entries(body).filter(([, value]) => value !== undefined))).toEqual({ name: "PKWT 12 bln" });
    });

    it("closes with no request when nothing changed", async () => {
        await openEdit();
        save();
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
        expect(mocks.updateContractType).not.toHaveBeenCalled();
    });

    it("shows a 409 category change of a used type on the category field (O-AC22)", async () => {
        mocks.updateContractType.mockRejectedValue(new ApiClientError(409, "Kategori tidak dapat diubah karena jenis ini dipakai kontrak", { code: "CONTRACT_TYPE_IN_USE", message: "Kategori tidak dapat diubah karena jenis ini dipakai kontrak" }));
        await openEdit();
        pickCategory("Tetap");
        save();
        expect(await screen.findByText("Kategori tidak dapat diubah karena jenis ini dipakai kontrak")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
        expect(store.get(errorAtom).message).toBeFalsy();
    });

    it("shows a 422 rule answer without details as one message and keeps the panel open (DS-M)", async () => {
        mocks.updateContractType.mockRejectedValue(new ApiClientError(422, "Jenis kontrak tidak dapat diubah", { code: "RULE", message: "Jenis kontrak tidak dapat diubah" }));
        await openEdit();
        pickCategory("Tetap");
        save();
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Jenis kontrak tidak dapat diubah"));
        // One channel: the toast. No field error and no form message in the panel.
        expect(inPanel().queryAllByRole("alert")).toHaveLength(0);
        expect(screen.getByRole("dialog").querySelector('[aria-invalid="true"]')).toBeNull();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });
});

describe("row actions: deactivate and delete (AC23)", () => {
    it("deactivates an active type and activates an inactive one", async () => {
        renderList();
        await screen.findByText("PKWT 12 bulan");
        openRowMenu(0);
        fireEvent.click(await screen.findByRole("menuitem", { name: "Nonaktifkan" }));
        await waitFor(() => expect(mocks.updateContractType).toHaveBeenCalledWith("t-fixed", { active: false }));
        cleanup();
        vi.clearAllMocks();
        renderList();
        await screen.findByText("Kontrak Lama");
        openRowMenu(2);
        fireEvent.click(await screen.findByRole("menuitem", { name: "Aktifkan" }));
        await waitFor(() => expect(mocks.updateContractType).toHaveBeenCalledWith("t-old", { active: true }));
    });

    it("shows a failed toggle as a toast", async () => {
        mocks.updateContractType.mockRejectedValue(new ApiClientError(500, "Server gagal", { code: "INTERNAL_SERVER_ERROR" }));
        renderList();
        await screen.findByText("PKWT 12 bulan");
        openRowMenu(0);
        fireEvent.click(await screen.findByRole("menuitem", { name: "Nonaktifkan" }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Server gagal"));
    });

    it("asks before it deletes, then deletes and closes the dialog", async () => {
        renderList();
        await screen.findByText("PKWT 12 bulan");
        openRowMenu(1);
        fireEvent.click(await screen.findByRole("menuitem", { name: "Hapus" }));
        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText("Hapus Jenis Kontrak PKWTT?")).toBeTruthy();
        expect(mocks.deleteContractType).not.toHaveBeenCalled();
        fireEvent.click(within(dialog).getByRole("button", { name: "Hapus" }));
        await waitFor(() => expect(mocks.deleteContractType).toHaveBeenCalledWith("t-perm"));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("keeps the dialog open and shows the 409 message for a type that a contract uses (O-AC23)", async () => {
        mocks.deleteContractType.mockRejectedValue(new ApiClientError(409, "Jenis kontrak dipakai kontrak dan tidak dapat dihapus. Nonaktifkan saja.", { code: "CONTRACT_TYPE_IN_USE" }));
        renderList();
        await screen.findByText("PKWT 12 bulan");
        openRowMenu(0);
        fireEvent.click(await screen.findByRole("menuitem", { name: "Hapus" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Hapus" }));
        await waitFor(() => expect(store.get(errorAtom).message).toBe("Jenis kontrak dipakai kontrak dan tidak dapat dihapus. Nonaktifkan saja."));
        expect(screen.getByRole("dialog")).toBeTruthy();
    });
});
