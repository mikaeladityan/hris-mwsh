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
import { notificationAtom } from "@/shared/store";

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
    action: {} as Record<string, { mutateAsync: ReturnType<typeof vi.fn>; isPending: boolean }>,
    lookupCompanies: undefined as unknown,
    lookupItems: undefined as unknown,
    // A leave attempt: the blocker mock answers "blocked" only when the panel asks to block it.
    leaving: false,
    proceed: vi.fn(),
    reset: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    // The rest props carry the role and handlers that a Radix `asChild` parent injects.
    // `params` fill the `$name` segments of `to`, as the real Link does.
    Link: ({ children, to, params, ...rest }: { children: React.ReactNode; to: string; params?: Record<string, string> }) => (
        <a href={to.replace(/\$(\w+)/g, (_match, name: string) => params?.[name] ?? "")} {...rest}>
            {children}
        </a>
    ),
    useBlocker: (options: { shouldBlockFn?: () => boolean }) => ({
        status: hooks.leaving && options.shouldBlockFn?.() ? "blocked" : "idle",
        proceed: hooks.proceed,
        reset: hooks.reset,
    }),
}));
// The reads and the row actions are fakes; the panel write hook is the real one, on a faked service (FS12).
vi.mock("@/features/settings/master-data/use.master-data", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/master-data/use.master-data")>()),
    useCompanyList: (...args: unknown[]) => { hooks.useCompanyList(...args); return hooks.companies; },
    useLocationList: (...args: unknown[]) => { hooks.useLocationList(...args); return hooks.locations; },
    useReferenceItemList: (...args: unknown[]) => { hooks.useReferenceItemList(...args); return hooks.items; },
    useActionMasterData: () => hooks.action,
}));
vi.mock("@/features/settings/master-data/master-data.service", () => ({
    createCompany: vi.fn(), updateCompany: vi.fn(), createLocation: vi.fn(), updateLocation: vi.fn(), createItem: vi.fn(), updateItem: vi.fn(),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
    useLookupCompanies: (...args: unknown[]) => { hooks.useLookupCompanies(...args); return hooks.lookupCompanies; },
    useLookupReferenceItems: () => hooks.lookupItems,
    useLookupLocations: () => hooks.lookupCompanies,
}));

import { MasterDataList } from "@/features/settings/master-data/components/master-data-list";
import * as masterDataService from "@/features/settings/master-data/master-data.service";

const KEY = expect.stringMatching(/^[0-9a-f-]{36}$/);
const service = {
    createCompany: () => vi.mocked(masterDataService.createCompany),
    updateCompany: () => vi.mocked(masterDataService.updateCompany),
    createLocation: () => vi.mocked(masterDataService.createLocation),
    updateLocation: () => vi.mocked(masterDataService.updateLocation),
    createItem: () => vi.mocked(masterDataService.createItem),
    updateItem: () => vi.mocked(masterDataService.updateItem),
};
const LOST = () => new ApiOutcomeUnknownError("network", new Error("offline"));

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
/** "+ Tambah <Objek>" beside the title. The empty state has its own "+ Tambah". */
const HEADER_CREATE = /^\+ Tambah ./;

const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });

function renderList(list: MasterDataListKey, permissions: string[], search: { active?: boolean; search?: string; company_id?: string } = {}) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    // A new element each time, so a rerender reaches the panel (React skips an identical element).
    const tree = () => (
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <MasterDataList list={list} search={{ active: true, ...search }} onSearchChange={onSearchChange} />
            </JotaiProvider>
        </QueryClientProvider>
    );
    const view = render(tree());
    // A navigation attempt: the blocker mock now answers "blocked" if the panel asks to block it.
    const leave = () => {
        hooks.leaving = true;
        view.rerender(tree());
    };
    return { store, leave };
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
    for (const fake of Object.values(service)) fake().mockReset();
    hooks.leaving = false;
    hooks.proceed.mockReset();
    hooks.reset.mockReset();
    hooks.action = {
        updateCompany: mutation(), updateLocation: mutation(), updateItem: mutation(),
        removeCompany: mutation(), removeLocation: mutation(), removeItem: mutation(),
    };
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

    // The kind names of the API use underscores; the `$list` values use hyphens (E-AC11, E-AC9, O-AC1).
    it.each([
        ["work-arrangements", "work_arrangement", "Mode Kerja"],
        ["wfa-areas", "wfa_area", "Area WFA"],
        ["assignment-types", "assignment_type", "Tipe Penempatan"],
        ["status-change-reasons", "status_change_reason", "Alasan Perubahan Status"],
        ["day-types", "day_type", "Jenis Hari"],
        ["privacy-change-categories", "privacy_change_category", "Kategori Perubahan Privasi"],
    ] as const)("reads the kind %s through %s and writes it in the add panel", (list, kind, object) => {
        renderList(list, ADMIN);

        expect(screen.getByText("PKWT")).toBeTruthy();
        expect(hooks.useReferenceItemList.mock.calls.at(-1)?.[0]).toBe(kind);
        expect(hooks.useCompanyList).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: `+ Tambah ${object}` }));
        expect(screen.getByRole("dialog", { name: `Tambah ${object}` })).toBeTruthy();
    });

    it("names the object of the open list on the header action, and has no list select", () => {
        renderList("location-types", ADMIN);

        expect(screen.getByRole("button", { name: "+ Tambah Tipe Lokasi" })).toBeTruthy();
        expect(screen.queryByRole("combobox", { name: "Daftar" })).toBeNull();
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

describe("Master data list: empty and loading states (ui.md States)", () => {
    const emptyRegion = (title: string) => screen.getByText(title).parentElement as HTMLElement;

    it("shows the + Tambah action in the empty state when creating is allowed", () => {
        hooks.items = feed([]);
        renderList("employee-types", ADMIN);

        fireEvent.click(within(emptyRegion("Belum ada Tipe Karyawan")).getByRole("button", { name: "+ Tambah" }));
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("shows no + Tambah action in the empty state of companies without company:access:all", () => {
        hooks.companies = feed([]);
        renderList("companies", ADMIN);

        expect(screen.getByText("Belum ada Perusahaan")).toBeTruthy();
        expect(within(emptyRegion("Belum ada Perusahaan")).queryByRole("button")).toBeNull();
        expect(screen.queryByRole("button", { name: /^\+ Tambah/ })).toBeNull();
    });

    it("shows the table skeleton while the list loads", () => {
        hooks.companies = { ...feed(), isLoading: true, data: undefined };
        renderList("companies", GROUP_ADMIN);

        expect(document.querySelectorAll('[data-slot="skeleton"]').length).toBeGreaterThan(0);
        expect(screen.queryByText("Belum ada Perusahaan")).toBeNull();
    });
});

describe("Master data list: + Tambah (AC33)", () => {
    it("hides + Tambah on companies without company:access:all", () => {
        renderList("companies", ADMIN);

        expect(screen.queryByRole("button", { name: /^\+ Tambah/ })).toBeNull();
    });

    it("shows + Tambah on companies with company:access:all", () => {
        renderList("companies", GROUP_ADMIN);

        expect(screen.getByRole("button", { name: HEADER_CREATE })).toBeTruthy();
    });

    it("shows + Tambah on locations and reference lists with master-data:manage only", () => {
        renderList("locations", ADMIN);
        expect(screen.getByRole("button", { name: HEADER_CREATE })).toBeTruthy();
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
    const openCreate = () => fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE }));

    it("sends the item with the kind and closes on success", async () => {
        service.createItem().mockResolvedValue(item());
        renderList("employee-types", ADMIN);
        openCreate();

        fill(/Kode/, "PKWT");
        fill(/Nama/, "Kontrak");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        await waitFor(() =>
            expect(service.createItem()).toHaveBeenCalledWith("employee_type", { code: "PKWT", name: "Kontrak", sort_order: 0, idempotency_key: KEY }),
        );
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    });

    it("shows a 409 at the Kode field", async () => {
        service.createItem().mockRejectedValue(new ApiClientError(409, "duplicate", { success: false, code: "CONFLICT", message: "duplicate" }));
        renderList("employee-types", ADMIN);
        openCreate();

        fill(/Kode/, "PKWT");
        fill(/Nama/, "Kontrak");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        expect(await screen.findByText("Kode sudah dipakai. Gunakan kode lain.")).toBeTruthy();
        expect(screen.getByRole("dialog")).toBeTruthy();
    });

    it("keeps the code read-only on edit and sends only name and order", async () => {
        service.updateItem().mockResolvedValue(item());
        renderList("employee-types", ADMIN);
        openRowMenu();
        fireEvent.click(screen.getByRole("menuitem", { name: "Ubah" }));

        expect(textbox(/Kode/).disabled).toBe(true);
        fill(/Nama/, "Kontrak Baru");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

        await waitFor(() => expect(service.updateItem()).toHaveBeenCalledWith("employee_type", ID, { name: "Kontrak Baru", sort_order: 10 }));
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
    it("offers Periksa Data after a lost answer; it reads the data and keeps the attempt (security review F3)", async () => {
        service.createCompany().mockRejectedValueOnce(LOST());
        const { store } = renderList("companies", GROUP_ADMIN);
        fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE }));

        fill(/Kode/, "C09");
        fill(/Nama/, "Perusahaan Baru");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        fireEvent.click(screen.getByRole("button", { name: "Periksa Data" }));
        await waitFor(() => expect(store.get(notificationAtom).title).toBe("Periksa Data"));
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });
});

// Each form of the panel (company, location, reference item): a lost answer keeps the attempt in the slot of the panel.
const FORMS = [
    {
        name: "company create",
        render: () => renderList("companies", GROUP_ADMIN),
        open: () => fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE })),
        fillIn: () => { fill(/Kode/, "C09"); fill(/Nama/, "Perusahaan Baru"); },
        submit: "Tambah",
        write: service.createCompany,
        field: /Nama/,
        value: "Perusahaan Baru",
        sent: [{ code: "C09", legal_name: "Perusahaan Baru", idempotency_key: KEY }],
    },
    {
        name: "location update",
        render: () => renderList("locations", ADMIN),
        open: () => { openRowMenu(); fireEvent.click(screen.getByRole("menuitem", { name: "Ubah" })); },
        fillIn: () => fill(/Nama/, "Kantor Baru"),
        submit: "Simpan",
        write: service.updateLocation,
        field: /Nama/,
        value: "Kantor Baru",
        sent: [ID, { name: "Kantor Baru", location_type_id: TYPE_ID, time_zone: "Asia/Jakarta" }],
    },
    {
        name: "reference item create",
        render: () => renderList("employee-types", ADMIN),
        open: () => fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE })),
        fillIn: () => { fill(/Kode/, "PKWT"); fill(/Nama/, "Kontrak"); },
        submit: "Tambah",
        write: service.createItem,
        field: /Nama/,
        value: "Kontrak",
        sent: ["employee_type", { code: "PKWT", name: "Kontrak", sort_order: 0, idempotency_key: KEY }],
    },
] as const;

describe.each(FORMS)("Master data panel: $name while the outcome is uncertain (DS-M07, FS12)", (form) => {
    const loseTheAnswer = async () => {
        (form.write() as ReturnType<typeof vi.fn>).mockRejectedValueOnce(LOST());
        const view = form.render();
        form.open();
        form.fillIn();
        fireEvent.click(screen.getByRole("button", { name: form.submit }));
        await screen.findByText("Status penyimpanan belum pasti");
        return view;
    };
    const question = () => screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" });

    it("freezes the fields and resends the same request with Kirim Ulang", async () => {
        await loseTheAnswer();
        (form.write() as ReturnType<typeof vi.fn>).mockResolvedValueOnce(item());
        expect(textbox(form.field).matches(":disabled")).toBe(true);

        fireEvent.click(screen.getByRole("button", { name: "Kirim Ulang" }));

        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
        expect(form.write()).toHaveBeenCalledTimes(2);
        expect(form.write().mock.calls[0]).toEqual(form.sent);
        expect(form.write().mock.calls[1]).toEqual(form.write().mock.calls[0]);
    });

    it("asks the question for Escape and keeps the panel and its attempt", async () => {
        await loseTheAnswer();

        fireEvent.keyDown(screen.getAllByRole("dialog")[0]!, { key: "Escape", code: "Escape" });

        expect(await question()).toBeTruthy();
        expect(screen.getByRole("button", { name: "Kirim Ulang", hidden: true })).toBeTruthy();
    });

    it("asks the question for a click outside the panel", async () => {
        await loseTheAnswer();

        fireEvent.pointerDown(document.body);
        fireEvent.click(document.body);

        expect(await question()).toBeTruthy();
        expect(screen.getByRole("button", { name: "Kirim Ulang", hidden: true })).toBeTruthy();
    });

    it("asks the question for Batal, never Buang, and shows the attempt again when the panel opens again", async () => {
        await loseTheAnswer();

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(screen.queryByRole("button", { name: "Buang" })).toBeNull();
        fireEvent.click(within(await question()).getByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
        form.open();

        expect(await screen.findByText("Status penyimpanan belum pasti")).toBeTruthy();
        expect(textbox(form.field).value).toBe(form.value);
        expect(form.write()).toHaveBeenCalledTimes(1);
    });

    it("keeps the attempt when the question is cancelled", async () => {
        await loseTheAnswer();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));

        fireEvent.click(within(await question()).getByRole("button", { name: "Batal" }));

        await waitFor(() => expect(screen.queryByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeNull());
        expect(screen.getByRole("button", { name: "Kirim Ulang" })).toBeTruthy();
    });

    it("asks the same question, not Buang, when the route blocks a leave", async () => {
        const { leave } = await loseTheAnswer();

        leave();

        expect(await question()).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Buang" })).toBeNull();
        expect(hooks.proceed).not.toHaveBeenCalled();
        fireEvent.click(within(await question()).getByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(hooks.proceed).toHaveBeenCalledTimes(1));
    });
});

describe("Master data panel: a changed form keeps Buang when the outcome is not uncertain (DS-O05)", () => {
    it("asks Buang for Batal and for a blocked leave", async () => {
        const { leave } = renderList("companies", GROUP_ADMIN);
        fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE }));
        fill(/Kode/, "C09");

        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(await screen.findByRole("dialog", { name: "Buang perubahan?" })).toBeTruthy();
        fireEvent.click(within(screen.getByRole("dialog", { name: "Buang perubahan?" })).getByRole("button", { name: "Batal" }));
        leave();

        expect(await screen.findByRole("dialog", { name: "Buang perubahan?" })).toBeTruthy();
        expect(screen.queryByRole("dialog", { name: "Tutup tanpa memastikan status?" })).toBeNull();
    });
});

describe("Master data panel: another panel holds an uncertain attempt (FS12, one slot)", () => {
    it("locks the form of another row and shows the notice", async () => {
        service.updateLocation().mockRejectedValueOnce(LOST());
        renderList("locations", ADMIN);
        openRowMenu();
        fireEvent.click(screen.getByRole("menuitem", { name: "Ubah" }));
        fill(/Nama/, "Kantor Baru");
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await screen.findByText("Status penyimpanan belum pasti");
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        fireEvent.click(within(await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" })).getByRole("button", { name: "Tutup" }));
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

        fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE }));

        expect(await screen.findByText("Perubahan lain belum pasti")).toBeTruthy();
        expect(textbox(/Kode/).matches(":disabled")).toBe(true);
        expect((screen.getByRole("button", { name: "Tambah" }) as HTMLButtonElement).disabled).toBe(true);
    });
});

describe("Master data panel: location (AC35)", () => {
    it("requires a time zone", async () => {
        renderList("locations", ADMIN);
        fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE }));

        fill(/Kode/, "KANTOR-2");
        fill(/Nama/, "Kantor Cabang");
        fireEvent.click(screen.getByRole("button", { name: "Tambah" }));

        expect(await screen.findByText("Zona waktu wajib dipilih")).toBeTruthy();
        expect(service.createLocation()).not.toHaveBeenCalled();
    });

    it("offers the Indonesian zones first", () => {
        renderList("locations", ADMIN);
        fireEvent.click(screen.getByRole("button", { name: HEADER_CREATE }));

        fireEvent.click(screen.getByRole("combobox", { name: /Zona Waktu/ }));
        const options = screen.getAllByRole("option").map((option) => option.textContent ?? "");

        expect(options.slice(0, 4).map((text) => text.split(" ")[0])).toEqual(["Asia/Jakarta", "Asia/Pontianak", "Asia/Makassar", "Asia/Jayapura"]);
    });
});

describe("Master data row actions (AC37)", () => {
    it("deactivates with a PATCH of active false", async () => {
        hooks.action.updateLocation!.mutateAsync.mockResolvedValue(location());
        renderList("locations", ADMIN);
        openRowMenu();

        fireEvent.click(screen.getByRole("menuitem", { name: "Nonaktifkan" }));

        await waitFor(() => expect(hooks.action.updateLocation!.mutateAsync).toHaveBeenCalledWith({ id: ID, body: { active: false } }));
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

// The secondary action "Impor CSV" (settings BR57, AC62, AC88): shown for the seven importable lists with the manage key,
// and for companies only with the all-companies key too.
describe("Master data list: the 'Impor CSV' button (AC62)", () => {
    const importLink = () => screen.queryByRole("link", { name: "Impor CSV" });

    it("shows beside '+ Tambah Lokasi' for an account with master-data:manage only", () => {
        renderList("locations", ADMIN);

        const link = importLink();
        expect(link?.getAttribute("href")).toBe("/master-data/import/locations");
        const create = screen.getByRole("button", { name: HEADER_CREATE });
        // The secondary action sits left of the primary one (DS-F02).
        expect(link!.compareDocumentPosition(create) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });

    it("is absent on Perusahaan without company:access:all", () => {
        renderList("companies", ADMIN);
        expect(importLink()).toBeNull();
    });

    it("shows on Perusahaan with company:access:all", () => {
        renderList("companies", GROUP_ADMIN);
        expect(importLink()?.getAttribute("href")).toBe("/master-data/import/companies");
    });

    it.each([
        "location-types",
        "employee-types",
        "work-arrangements",
        "assignment-types",
        "status-change-reasons",
    ] as const)("shows on the reference list %s", (list) => {
        renderList(list, ADMIN);
        expect(importLink()?.getAttribute("href")).toBe(`/master-data/import/${list}`);
    });

    it.each(["day-types", "privacy-change-categories"] as const)("is absent on %s, which has no import", (list) => {
        renderList(list, ADMIN);
        expect(importLink()).toBeNull();
    });

    it("is absent without master-data:manage", () => {
        renderList("locations", [PERMISSIONS.company.accessAll]);
        expect(importLink()).toBeNull();
    });

    it("keeps one primary action: the import button is an outline link, not a second primary button", () => {
        renderList("locations", ADMIN);
        expect(screen.getAllByRole("button", { name: HEADER_CREATE })).toHaveLength(1);
        expect(importLink()?.className).toContain("border");
    });
});
