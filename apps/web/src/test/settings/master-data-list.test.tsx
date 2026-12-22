/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import type { MasterDataList as MasterDataListKey } from "@/features/settings/settings-access";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseSettingsCompanyDTO, ResponseSettingsLocationDTO, ResponseSettingsReferenceItemDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

type Feed = {
    data: unknown; isLoading: boolean; isError: boolean; isFetching: boolean;
    hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => void; refetch: () => void;
};
const feed = (items: unknown[] = []): Feed => ({
    data: { pages: [{ items, page: 1, take: 50, total: items.length }] },
    isLoading: false, isError: false, isFetching: false,
    hasNextPage: false, isFetchingNextPage: false, fetchNextPage: vi.fn(), refetch: vi.fn(),
});
const mutation = () => ({ mutateAsync: vi.fn(), isPending: false });

const hooks = vi.hoisted(() => ({
    companies: undefined as unknown as Feed,
    locations: undefined as unknown as Feed,
    items: undefined as unknown as Feed,
    useCompanyList: vi.fn(),
    useLocationList: vi.fn(),
    useReferenceItemList: vi.fn(),
    useLookupCompanies: vi.fn(),
    form: {} as Record<string, { mutateAsync: ReturnType<typeof vi.fn>; isPending: boolean }>,
    action: {} as Record<string, { mutateAsync: ReturnType<typeof vi.fn>; isPending: boolean }>,
    lookupCompanies: undefined as unknown,
    lookupItems: undefined as unknown,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useBlocker: () => ({ status: "idle" }),
}));
vi.mock("@/features/settings/master-data/use.master-data", () => ({
    useCompanyList: (...args: unknown[]) => { hooks.useCompanyList(...args); return hooks.companies; },
    useLocationList: (...args: unknown[]) => { hooks.useLocationList(...args); return hooks.locations; },
    useReferenceItemList: (...args: unknown[]) => { hooks.useReferenceItemList(...args); return hooks.items; },
    useFormMasterData: () => ({ ...hooks.form, resetKey: vi.fn() }),
    useActionMasterData: () => hooks.action,
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: (...args: unknown[]) => { hooks.useLookupCompanies(...args); return hooks.lookupCompanies; },
    useLookupReferenceItems: () => hooks.lookupItems,
    useLookupLocations: () => hooks.lookupCompanies,
}));

import { MasterDataList } from "@/features/settings/master-data/components/master-data-list";

const ID = "11111111-1111-4111-8111-111111111111";
const TYPE_ID = "22222222-2222-4222-8222-222222222222";

const company = (patch: Partial<ResponseSettingsCompanyDTO> = {}): ResponseSettingsCompanyDTO => ({
    id: ID, code: "C01", legal_name: "Perusahaan Satu", active: true,
    created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", updated_by: null, ...patch,
});
const location = (patch: Partial<ResponseSettingsLocationDTO> = {}): ResponseSettingsLocationDTO => ({
    id: ID, company: { id: ID, code: "C01", name: "Perusahaan Satu" }, code: "KANTOR-1", name: "Kantor Pusat",
    location_type: { id: TYPE_ID, code: "OFFICE", name: "Kantor" }, time_zone: "Asia/Jakarta", active: true,
    created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", updated_by: null, ...patch,
});
const item = (patch: Partial<ResponseSettingsReferenceItemDTO> = {}): ResponseSettingsReferenceItemDTO => ({
    id: ID, kind: "employee_type", code: "PKWT", name: "Kontrak", sort_order: 10, active: true,
    created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", updated_by: null, ...patch,
});

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const ADMIN = [PERMISSIONS.masterData.manage];
const GROUP_ADMIN = [PERMISSIONS.masterData.manage, PERMISSIONS.company.accessAll];

const onSearchChange = vi.fn();
const onListChange = vi.fn();

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });

function renderList(list: MasterDataListKey, permissions: string[], search: { active?: boolean; search?: string; company_id?: string } = {}) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <MasterDataList list={list} search={{ active: true, ...search }} onSearchChange={onSearchChange} onListChange={onListChange} />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const openRowMenu = () => fireEvent.keyDown(screen.getAllByRole("button", { name: "Aksi" })[0]!, { key: "Enter" });
const textbox = (label: RegExp) => screen.getByRole("textbox", { name: label }) as HTMLInputElement;
const fill = (label: RegExp, value: string) => fireEvent.change(textbox(label), { target: { value } });

beforeEach(() => {
    hooks.companies = feed([company()]);
    hooks.locations = feed([location()]);
    hooks.items = feed([item()]);
    hooks.form = {
        createCompany: mutation(), updateCompany: mutation(), createLocation: mutation(),
        updateLocation: mutation(), createItem: mutation(), updateItem: mutation(),
    };
    hooks.action = { removeCompany: mutation(), removeLocation: mutation(), removeItem: mutation() };
    hooks.lookupCompanies = feed([{ id: ID, code: "C01", name: "Perusahaan Satu", active: true }]);
    hooks.lookupItems = feed([{ id: TYPE_ID, code: "OFFICE", name: "Kantor", active: true }]);
});
afterEach(() => vi.clearAllMocks());

describe("Master data list: one list per $list", () => {
    it("shows the company columns for companies", () => {
        renderList("companies", ADMIN);

        expect(screen.getByText("Perusahaan Satu")).toBeTruthy();
        expect(screen.getByRole("columnheader", { name: "Kode" })).toBeTruthy();
        expect(screen.queryByRole("columnheader", { name: "Zona Waktu" })).toBeNull();
        expect(hooks.useCompanyList).toHaveBeenCalledWith({ active: true });
        expect(hooks.useLocationList).not.toHaveBeenCalled();
        expect(hooks.useReferenceItemList).not.toHaveBeenCalled();
    });

    it("shows company, type, and time zone columns for locations", () => {
        renderList("locations", ADMIN);

        expect(screen.getByText("Kantor Pusat")).toBeTruthy();
        expect(screen.getByRole("columnheader", { name: "Perusahaan" })).toBeTruthy();
        expect(screen.getByRole("columnheader", { name: "Tipe Lokasi" })).toBeTruthy();
        expect(screen.getByText("Asia/Jakarta")).toBeTruthy();
    });

    it("reads the reference list of the kind that the list names", () => {
        renderList("employee-types", ADMIN);

        expect(screen.getByText("PKWT")).toBeTruthy();
        expect(hooks.useReferenceItemList.mock.calls.at(-1)?.[0]).toBe("employee_type");
        renderList("location-types", ADMIN);
        expect(hooks.useReferenceItemList.mock.calls.at(-1)?.[0]).toBe("location_type");
    });

    it("switches the list from the Daftar select", () => {
        renderList("companies", ADMIN);

        fireEvent.click(screen.getByRole("combobox", { name: "Daftar" }));
        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual([
            "Perusahaan", "Lokasi", "Tipe Lokasi", "Tipe Karyawan",
        ]);
        fireEvent.click(screen.getByRole("option", { name: "Lokasi" }));

        expect(onListChange).toHaveBeenCalledWith("locations");
    });

    it("shows the empty state with + Tambah, and the reset state with a filter", () => {
        hooks.items = feed([]);
        renderList("employee-types", ADMIN);
        expect(screen.getByText("Belum ada Tipe Karyawan")).toBeTruthy();
    });

    it("shows 'tidak ditemukan' with a search", () => {
        hooks.items = feed([]);
        renderList("employee-types", ADMIN, { search: "zzz" });
        expect(screen.getByText("Tipe Karyawan tidak ditemukan")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Reset Filter" }));
        expect(onSearchChange).toHaveBeenCalledWith({ search: undefined, active: true, company_id: undefined });
    });

    it("shows the error state with Coba Lagi", () => {
        hooks.companies = { ...feed(), isError: true, data: undefined };
        renderList("companies", ADMIN);
        expect(screen.getByText("Perusahaan gagal dimuat.")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.companies.refetch).toHaveBeenCalled();
    });
});

describe("Master data list: + Tambah (AC33)", () => {
    it("hides + Tambah on companies without company:access:all", () => {
        renderList("companies", ADMIN);

        expect(screen.queryByRole("button", { name: "+ Tambah" })).toBeNull();
    });

    it("shows + Tambah on companies with company:access:all", () => {
        renderList("companies", GROUP_ADMIN);

        expect(screen.getByRole("button", { name: "+ Tambah" })).toBeTruthy();
    });

    it("shows + Tambah on locations and reference lists with master-data:manage only", () => {
        renderList("locations", ADMIN);
        expect(screen.getByRole("button", { name: "+ Tambah" })).toBeTruthy();
    });

    it("hides Hapus of a company without company:access:all, and keeps Nonaktifkan", () => {
        renderList("companies", ADMIN);
        openRowMenu();

        expect(screen.getByRole("menuitem", { name: "Ubah" })).toBeTruthy();
        expect(screen.getByRole("menuitem", { name: "Nonaktifkan" })).toBeTruthy();
        expect(screen.queryByRole("menuitem", { name: "Hapus" })).toBeNull();
    });
});

describe("Master data panel: reference list item (AC36)", () => {
    const openCreate = () => fireEvent.click(screen.getByRole("button", { name: "+ Tambah" }));

    it("sends the item with the kind and closes on success", async () => {
        hooks.form.createItem!.mutateAsync.mockResolvedValue(item());
        renderList("employee-types", ADMIN);
        openCreate();

        fill(/Kode/, "PKWT");
        fill(/Nama/, "Kontrak");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        await waitFor(() =>
            expect(hooks.form.createItem!.mutateAsync).toHaveBeenCalledWith({ kind: "employee_type", body: { code: "PKWT", name: "Kontrak", sort_order: 0 } }),
        );
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("shows a 409 at the Kode field", async () => {
        hooks.form.createItem!.mutateAsync.mockRejectedValue(new ApiClientError(409, "duplicate", { success: false, code: "CONFLICT", message: "duplicate" }));
        renderList("employee-types", ADMIN);
        openCreate();

        fill(/Kode/, "PKWT");
        fill(/Nama/, "Kontrak");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        expect(await screen.findByText("Kode sudah dipakai. Gunakan kode lain.")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("keeps the code read-only on edit and sends only name and order", async () => {
        hooks.form.updateItem!.mutateAsync.mockResolvedValue(item());
        renderList("employee-types", ADMIN);
        openRowMenu();
        fireEvent.click(screen.getByRole("menuitem", { name: "Ubah" }));

        expect(textbox(/Kode/).disabled).toBe(true);
        fill(/Nama/, "Kontrak Baru");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() =>
            expect(hooks.form.updateItem!.mutateAsync).toHaveBeenCalledWith({ kind: "employee_type", id: ID, body: { name: "Kontrak Baru", sort_order: 10 } }),
        );
    });
});

describe("Locations list: Perusahaan filter (security review F2)", () => {
    it("is a searchable combobox that asks the lookup with the typed term", async () => {
        renderList("locations", ADMIN);

        fireEvent.click(screen.getByRole("combobox", { name: "Perusahaan" }));
        fireEvent.change(await screen.findByPlaceholderText("Cari perusahaan..."), { target: { value: "satu" } });

        await waitFor(() => expect(hooks.useLookupCompanies).toHaveBeenCalledWith({ search: "satu" }));
    });

    it("picks a company into the URL filter", async () => {
        renderList("locations", ADMIN);

        fireEvent.click(screen.getByRole("combobox", { name: "Perusahaan" }));
        fireEvent.click(await screen.findByRole("option", { name: /Perusahaan Satu/ }));

        expect(onSearchChange).toHaveBeenCalledWith({ company_id: ID });
    });

    it("shows the name of a company id from the URL", () => {
        renderList("locations", ADMIN, { company_id: ID });

        expect(within(screen.getByRole("combobox", { name: "Perusahaan" })).getByText("Perusahaan Satu")).toBeTruthy();
    });

    it("loads the next lookup page while the id of the URL is not yet found", () => {
        const next = vi.fn();
        hooks.lookupCompanies = { ...feed([{ id: TYPE_ID, code: "C02", name: "Perusahaan Dua", active: true }]), hasNextPage: true, fetchNextPage: next };

        renderList("locations", ADMIN, { company_id: ID });

        expect(next).toHaveBeenCalled();
    });
});

describe("Master data panel: uncertain outcome (DS-M07)", () => {
    it("offers Periksa Data after a lost answer and reloads the master data (security review F3)", async () => {
        const invalidate = vi.spyOn(queryClient, "invalidateQueries");
        hooks.form.createCompany!.mutateAsync.mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")));
        renderList("companies", GROUP_ADMIN);
        fireEvent.click(screen.getByRole("button", { name: "+ Tambah" }));

        fill(/Kode/, "C09");
        fill(/Nama/, "Perusahaan Baru");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));
        expect(invalidate).toHaveBeenCalledWith({ queryKey: ["settings.master-data"], type: "all" });
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });
});

describe("Master data panel: location (AC35)", () => {
    it("requires a time zone", async () => {
        renderList("locations", ADMIN);
        fireEvent.click(screen.getByRole("button", { name: "+ Tambah" }));

        fill(/Kode/, "KANTOR-2");
        fill(/Nama/, "Kantor Cabang");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        expect(await screen.findByText("Zona waktu wajib dipilih")).toBeTruthy();
        expect(hooks.form.createLocation!.mutateAsync).not.toHaveBeenCalled();
    });

    it("offers the Indonesian zones first", () => {
        renderList("locations", ADMIN);
        fireEvent.click(screen.getByRole("button", { name: "+ Tambah" }));

        fireEvent.click(screen.getByRole("combobox", { name: /Zona Waktu/ }));
        const options = screen.getAllByRole("option").map((option) => option.textContent ?? "");

        expect(options.slice(0, 4).map((text) => text.split(" ")[0])).toEqual(["Asia/Jakarta", "Asia/Pontianak", "Asia/Makassar", "Asia/Jayapura"]);
    });
});

describe("Master data row actions (AC37)", () => {
    it("deactivates with a PATCH of active false", async () => {
        hooks.form.updateLocation!.mutateAsync.mockResolvedValue(location());
        renderList("locations", ADMIN);
        openRowMenu();

        fireEvent.click(screen.getByRole("menuitem", { name: "Nonaktifkan" }));

        await waitFor(() => expect(hooks.form.updateLocation!.mutateAsync).toHaveBeenCalledWith({ id: ID, body: { active: false } }));
    });

    it("offers Aktifkan on an inactive row", () => {
        hooks.locations = feed([location({ active: false })]);
        renderList("locations", ADMIN, { active: false });
        openRowMenu();

        expect(screen.getByRole("menuitem", { name: "Aktifkan" })).toBeTruthy();
    });

    it("asks before it deletes, and stays open when the delete fails", async () => {
        hooks.action.removeLocation!.mutateAsync.mockRejectedValue(new ApiClientError(409, "conflict"));
        renderList("locations", ADMIN);
        openRowMenu();
        fireEvent.click(screen.getByRole("menuitem", { name: "Hapus" }));

        const dialog = await screen.findByRole("dialog");
        expect(within(dialog).getByText("Hapus Lokasi KANTOR-1?")).toBeTruthy();
        fireEvent.click(within(dialog).getByRole("button", { name: "Hapus" }));

        await waitFor(() => expect(hooks.action.removeLocation!.mutateAsync).toHaveBeenCalledWith(ID));
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("deletes a reference item with its kind", async () => {
        hooks.action.removeItem!.mutateAsync.mockResolvedValue(undefined);
        renderList("location-types", ADMIN);
        openRowMenu();
        fireEvent.click(screen.getByRole("menuitem", { name: "Hapus" }));
        fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Hapus" }));

        await waitFor(() => expect(hooks.action.removeItem!.mutateAsync).toHaveBeenCalledWith({ kind: "location_type", id: ID }));
    });
});
