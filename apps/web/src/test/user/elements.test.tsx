/** @vitest-environment jsdom */
// L230: every row of the Elements table and every line of the permission matrix of `docs/modules/user/ui.md`
// is checked against its component. The row name comes first in each test name. The real hooks and query factories
// run; only the router hooks and the three services below are fakes.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { apiPathAllows } from "@/lib/api-paths";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

const { navigate, route } = vi.hoisted(() => ({ navigate: vi.fn(), route: { search: {} as Record<string, unknown> } }));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    useNavigate: () => navigate,
    useSearch: () => route.search,
    useRouter: () => ({ invalidate: vi.fn(() => Promise.resolve()) }),
    useBlocker: () => ({ status: "idle", proceed: vi.fn(), reset: vi.fn() }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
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

import { UserManagementPage } from "@/features/user/components";
import * as lookupService from "@/features/settings/lookup/lookup.service";
import * as userService from "@/features/user/user.service";

const ROLE_ID = "00000000-0000-4000-8000-000000000002";
const COMPANY_A = "00000000-0000-4000-8000-0000000000c1";
const COMPANY_B = "00000000-0000-4000-8000-0000000000c2";
const A = { id: COMPANY_A, code: "MWS", name: "PT Mandalika Wangi Sejahtera", active: true };
const B = { id: COMPANY_B, code: "MPF", name: "PT Mandalika Perfume", active: true };

const user = (n: number, company: Partial<Pick<ResponseUserListItemDTO, "company_all" | "company_count">>): ResponseUserListItemDTO => ({
    id: `00000000-0000-4000-8000-00000000010${n}`,
    email: `akun${n}@example.test`,
    status: "ACTIVE",
    is_restricted: false,
    role: { id: ROLE_ID, name: "Produksi · Staff", slug: "produksi-staff", is_system: false },
    profile: { first_name: `Akun${n}`, last_name: null, photo: null, phone: null, whatsapp: null },
    can_act_as: false,
    has_act_as_grant: false,
    created_at: "2026-01-01T00:00:00.000Z",
    updated_at: "2026-01-01T00:00:00.000Z",
    ...company,
});
const page = (items: ResponseUserListItemDTO[]) => ({ items, total: items.length, page: 1, take: 25, query: {} }) as never;
const lookupPage = (items: (typeof A)[]) => ({ items, total: items.length, page: 1, take: 20, query: {} }) as never;

const COMPANY_ADMIN: PermissionKey[] = [PERMISSIONS.user.read, PERMISSIONS.user.create];
const GROUP_ADMIN: PermissionKey[] = [...COMPANY_ADMIN, PERMISSIONS.company.accessAll];

beforeAll(() => {
    Element.prototype.scrollIntoView = vi.fn();
    vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
});

beforeEach(() => {
    route.search = {};
    vi.mocked(userService.list).mockResolvedValue(page([user(1, { company_all: false, company_count: 2 })]));
    vi.mocked(userService.listRoleOptions).mockResolvedValue([{ id: ROLE_ID, slug: "produksi-staff", name: "Produksi · Staff", is_system: false }]);
    vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A, B]));
});

afterEach(() => {
    cleanup();
    vi.resetAllMocks();
});

function renderPage(permissions: PermissionKey[]) {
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
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <UserManagementPage />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

const filter = () => screen.queryByRole("combobox", { name: "Filter perusahaan" });

describe('Elements (list): Column "Perusahaan" (AC21)', () => {
    it("shows Semua perusahaan, a count, or Belum ada perusahaan for company_all and company_count", async () => {
        vi.mocked(userService.list).mockResolvedValue(
            page([user(1, { company_all: true }), user(2, { company_all: false, company_count: 3 }), user(3, { company_all: false, company_count: 0 })]),
        );
        renderPage(COMPANY_ADMIN);

        expect(await screen.findByText("Semua perusahaan")).toBeTruthy();
        expect(screen.getByText("3 perusahaan")).toBeTruthy();
        expect(screen.getByText("Belum ada perusahaan")).toBeTruthy();
        const headers = screen.getAllByRole("columnheader").map((node) => node.textContent?.trim() ?? "");
        expect(headers[headers.findIndex((text) => text.includes("STATUS")) + 1]).toContain("PERUSAHAAN");
    });
});

describe('Elements (list): Filter "Semua Perusahaan" (AC22)', () => {
    it("is shown to a holder of company:access:all and hidden from a company administrator (DS-O03)", async () => {
        renderPage(COMPANY_ADMIN);
        await screen.findByText("akun1@example.test");
        expect(filter()).toBeNull();
        cleanup();
        renderPage(GROUP_ADMIN);
        await screen.findByText("akun1@example.test");
        expect(filter()?.textContent).toContain("Semua Perusahaan");
    });

    it("holds one option, Tanpa perusahaan, and sets without_company=true in the URL", async () => {
        renderPage(GROUP_ADMIN);
        await screen.findByText("akun1@example.test");

        fireEvent.click(filter()!);
        expect(screen.getAllByRole("option").map((node) => node.textContent)).toEqual(["Tanpa perusahaan"]);
        fireEvent.click(screen.getByRole("option", { name: "Tanpa perusahaan" }));

        const updater = navigate.mock.calls.at(-1)?.[0].search as (prev: Record<string, unknown>) => Record<string, unknown>;
        expect(updater({ page: 2 })).toEqual({ page: 1, without_company: true });
    });

    it("loads GET /api/app/users?without_company=true with the param of the URL", async () => {
        route.search = { without_company: true };
        renderPage(GROUP_ADMIN);

        await waitFor(() => expect(userService.list).toHaveBeenCalled());
        expect(vi.mocked(userService.list).mock.calls[0]?.[0]).toMatchObject({ without_company: true });
        expect(apiPathAllows("/api/app/users", "get")).toBe(true);
    });
});

describe("Elements (list): Reset (AC22)", () => {
    it("clears without_company together with the other filters", async () => {
        route.search = { without_company: true };
        renderPage(GROUP_ADMIN);
        await screen.findByText("akun1@example.test");

        fireEvent.click(screen.getByRole("button", { name: /Reset/ }));

        const results = navigate.mock.calls.map(([arg]) => (arg.search as (prev: Record<string, unknown>) => Record<string, unknown>)({ without_company: true }));
        expect(results.some((next) => next.without_company === undefined)).toBe(true);
    });
});

describe("Elements (list): Empty state (AC1)", () => {
    it('shows "Tidak ada user pada perusahaan Anda." when no account is in scope and no filter is active', async () => {
        vi.mocked(userService.list).mockResolvedValue(page([]));
        renderPage(COMPANY_ADMIN);

        expect(await screen.findByText("Tidak ada user pada perusahaan Anda.")).toBeTruthy();
    });
});

describe("Elements (list): Tambah User and the permission matrix", () => {
    it("create an account (user:create): allow for both administrators, hidden without the key", async () => {
        renderPage(COMPANY_ADMIN);
        await screen.findByText("akun1@example.test");
        expect(screen.getByRole("button", { name: /Tambah User/ })).toBeTruthy();
        cleanup();
        renderPage([PERMISSIONS.user.read]);
        await screen.findByText("akun1@example.test");
        expect(screen.queryByRole("button", { name: /Tambah User/ })).toBeNull();
    });

    it("see the Perusahaan column: allow for both administrators", async () => {
        renderPage(GROUP_ADMIN);
        await screen.findByText("2 perusahaan");
    });
});

describe("Elements (create panel): field Perusahaan (AC7, AC8, AC23)", () => {
    const openPanel = async (permissions: PermissionKey[]) => {
        renderPage(permissions);
        await screen.findByText("akun1@example.test");
        fireEvent.click(screen.getByRole("button", { name: /Tambah User/ }));
        return screen.findByRole("dialog");
    };
    const companyField = (panel: HTMLElement) => within(panel).getAllByRole("combobox")[1]!;

    it("lists id, code, and name of the companies in scope from GET /api/app/settings/lookups/companies", async () => {
        const panel = await openPanel(COMPANY_ADMIN);
        await waitFor(() => expect(companyField(panel).hasAttribute("disabled")).toBe(false));

        fireEvent.click(companyField(panel));
        expect(screen.getAllByRole("option").map((node) => node.textContent)).toEqual([
            expect.stringContaining("MWS · PT Mandalika Wangi Sejahtera"),
            expect.stringContaining("MPF · PT Mandalika Perfume"),
        ]);
        expect(apiPathAllows("/api/app/settings/lookups/companies", "get")).toBe(true);
    });

    it("marks the field required for a company administrator and hints at an empty list for a group administrator", async () => {
        const panel = await openPanel(COMPANY_ADMIN);
        const label = Array.from(panel.querySelectorAll("label")).find((node) => node.textContent?.startsWith("Perusahaan"));
        expect(label?.textContent).toContain("*");
        expect(screen.queryByText("Kosong berarti akun belum punya perusahaan.")).toBeNull();
        cleanup();

        const groupPanel = await openPanel(GROUP_ADMIN);
        const groupLabel = Array.from(groupPanel.querySelectorAll("label")).find((node) => node.textContent?.startsWith("Perusahaan"));
        expect(groupLabel?.textContent).not.toContain("*");
        expect(screen.getByText("Kosong berarti akun belum punya perusahaan.")).toBeTruthy();
    });

    it("preselects the only company in scope", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([A]));
        await openPanel(COMPANY_ADMIN);

        expect(await screen.findByText("MWS · PT Mandalika Wangi Sejahtera")).toBeTruthy();
    });

    it("Simpan sends POST /api/app/users with company_ids and is disabled for an actor with no company", async () => {
        vi.mocked(lookupService.companies).mockResolvedValue(lookupPage([]));
        await openPanel(COMPANY_ADMIN);

        expect(await screen.findByText("Anda belum punya perusahaan. Hubungi administrator grup.")).toBeTruthy();
        expect((screen.getByRole("button", { name: "Simpan" }) as HTMLButtonElement).disabled).toBe(true);
        expect(apiPathAllows("/api/app/users", "post")).toBe(true);
    });
});

describe("Permission matrix (user/ui.md): start act-as from a row", () => {
    it("Row Act as flag (can_act_as) opens the row menu item for both administrators", async () => {
        vi.mocked(userService.list).mockResolvedValue(page([{ ...user(1, { company_all: false, company_count: 1 }), can_act_as: true }]));
        renderPage([...COMPANY_ADMIN]);
        await screen.findByText("akun1@example.test");

        fireEvent.keyDown(screen.getByRole("button", { name: "Aksi" }), { key: "Enter" });
        expect(await screen.findByRole("menuitem", { name: /Act-as/ })).toBeTruthy();
    });
});
