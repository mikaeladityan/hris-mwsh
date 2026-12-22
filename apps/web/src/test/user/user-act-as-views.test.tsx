/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { flexRender, type ColumnDef } from "@tanstack/react-table";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { PERMISSIONS } from "@/shared/permissions";

const state = vi.hoisted(() => ({
    users: [] as unknown[],
    targets: { data: undefined as unknown, isLoading: false, isError: false },
    search: "",
}));

vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
// The real DataTable virtualizes rows, which jsdom cannot measure. The stub keeps the real column renderers.
vi.mock("@/components/ui/table/data", () => ({
    DataTable: ({ columns, data }: { columns: ColumnDef<{ id: string }>[]; data: { id: string }[] }) => (
        <table>
            <thead>
                <tr>
                    {columns.map((column) => (
                        <th key={column.id}>{typeof column.header === "string" ? column.header : ""}</th>
                    ))}
                </tr>
            </thead>
            <tbody>
                {data.map((row) => (
                    <tr key={row.id}>
                        {columns.map((column) => (
                            <td key={column.id}>
                                {/* reason: the stub passes only what the column cells read (`row.original`). */}
                                {flexRender(column.cell, { row: { original: row } } as never)}
                            </td>
                        ))}
                    </tr>
                ))}
            </tbody>
        </table>
    ),
}));
vi.mock("@/features/user/use.user", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/user/use.user")>()),
    useUserTableState: () => ({
        search: state.search,
        setSearch: vi.fn(),
        status: undefined,
        roleId: undefined,
        page: 1,
        take: 20,
        queryParams: { page: 1, take: 20, search: state.search || undefined },
        setPage: vi.fn(),
        setPageSize: vi.fn(),
        setStatus: vi.fn(),
        setRole: vi.fn(),
    }),
    useUserQuery: () => ({ items: state.users, total: state.users.length, isLoading: false, isFetching: false, isError: false }),
    useRoleOptions: () => ({ options: [], isLoading: false }),
}));
vi.mock("@/features/me/act-as/use.act-as", () => ({ useActAsTargets: () => state.targets }));
vi.mock("@/features/user/act-as-grant/components/act-as-grant-dialog", () => ({
    ActAsGrantDialog: ({ user }: { user: { email: string } }) => <div role="dialog" aria-label="Atur act-as">{user.email}</div>,
}));

vi.mock("@/features/me/act-as/components/act-as-start-confirm", () => ({
    ActAsStartConfirm: ({ target }: { target: { id: string; email: string; name: string } }) => (
        <div role="dialog" aria-label="Mulai act-as">{`${target.id}|${target.email}|${target.name}`}</div>
    ),
}));

import { UserManagementPage } from "@/features/user/components";

const ROLE = { id: "99999999-9999-4999-8999-999999999999", slug: "staff", name: "Staff Keuangan", is_system: false };
function row(id: string, email: string, extra: Record<string, unknown> = {}) {
    return {
        id,
        email,
        status: "ACTIVE",
        is_restricted: false,
        role: ROLE,
        profile: { first_name: email.split("@")[0], last_name: null, photo: null, phone: null, whatsapp: null },
        created_at: new Date("2026-11-17T09:00:00.000Z"),
        updated_at: new Date("2026-11-17T09:00:00.000Z"),
        can_act_as: false,
        has_act_as_grant: null,
        ...extra,
    };
}

function makeUser(overrides: Partial<AuthUser> = {}): AuthUser {
    return {
        id: "me",
        email: "me@example.test",
        status: "ACTIVE",
        role: "manager",
        permissions: [],
        profile: { first_name: "Me", last_name: null, photo: null },
        ...overrides,
    };
}

function renderPage(user: AuthUser) {
    const store = createStore();
    store.set(currentUserAtom, user);
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>
                <UserManagementPage />
            </JotaiProvider>
        </QueryClientProvider>,
    );
}

function openRowMenu(email: string) {
    const rowElement = screen.getByText(email).closest("tr") as HTMLElement;
    fireEvent.pointerDown(within(rowElement).getByRole("button", { name: "Aksi" }), { button: 0, ctrlKey: false, pointerType: "mouse" });
}

const SYSTEM = makeUser({ is_system: true });
const ADMIN = makeUser({ permissions: [PERMISSIONS.user.read, PERMISSIONS.user.update] });
const GRANTEE_WITH_READ = makeUser({ permissions: [PERMISSIONS.user.read] });
const GRANTEE_WITHOUT_READ = makeUser();

beforeEach(() => {
    state.users = [
        row("a1", "sari@example.test", { can_act_as: true, has_act_as_grant: false }),
        row("a2", "budi@example.test", { can_act_as: false, has_act_as_grant: true }),
    ];
    state.targets = { data: undefined, isLoading: false, isError: false };
    state.search = "";
});

afterEach(() => vi.clearAllMocks());

describe("Manage User full view (AC26, AC28)", () => {
    it("shows Act-as in the row menu only for rows with can_act_as (AC26)", async () => {
        renderPage(GRANTEE_WITH_READ);

        openRowMenu("sari@example.test");
        expect(await screen.findByRole("menuitem", { name: /^Act-as$/ })).toBeTruthy();
        fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    });

    it("hides Act-as for a row without can_act_as", () => {
        state.users = [row("a2", "budi@example.test", { can_act_as: false })];

        renderPage(GRANTEE_WITH_READ);

        // No user:update and no user:delete: the whole menu is absent for this row.
        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
    });

    it("opens the Mulai act-as confirm for the chosen row (AC5)", async () => {
        renderPage(GRANTEE_WITH_READ);

        openRowMenu("sari@example.test");
        fireEvent.click(await screen.findByRole("menuitem", { name: /^Act-as$/ }));

        expect((await screen.findByRole("dialog", { name: "Mulai act-as" })).textContent).toBe("a1|sari@example.test|sari");
    });

    it("shows the Act-as badge column and Atur act-as to a system account (AC28)", async () => {
        renderPage(SYSTEM);

        expect(screen.getByRole("columnheader", { name: "ACT-AS" })).toBeTruthy();
        const grantedRow = screen.getByText("budi@example.test").closest("tr") as HTMLElement;
        expect(within(grantedRow).getByText("Act-as")).toBeTruthy();
        const plainRow = screen.getByText("sari@example.test").closest("tr") as HTMLElement;
        expect(within(plainRow).queryByText("Act-as")).toBeNull();

        openRowMenu("sari@example.test");
        expect(await screen.findByRole("menuitem", { name: "Atur act-as" })).toBeTruthy();
    });

    it("offers Atur act-as on a suspended non-system row to a system account (BR14)", async () => {
        state.users = [row("a3", "dewi@example.test", { status: "SUSPENDED", has_act_as_grant: true })];

        renderPage(SYSTEM);

        openRowMenu("dewi@example.test");
        expect(await screen.findByRole("menuitem", { name: "Atur act-as" })).toBeTruthy();
        expect(screen.getByRole("menuitem", { name: "Aktifkan Kembali" })).toBeTruthy();
    });

    it("hides Atur act-as on a suspended row from an admin who is not a system account", async () => {
        state.users = [row("a3", "dewi@example.test", { status: "SUSPENDED" })];

        renderPage(ADMIN);

        openRowMenu("dewi@example.test");
        await screen.findByRole("menuitem", { name: "Aktifkan Kembali" });
        expect(screen.queryByRole("menuitem", { name: "Atur act-as" })).toBeNull();
    });

    it("opens the Atur act-as dialog for the chosen row", async () => {
        renderPage(SYSTEM);

        openRowMenu("sari@example.test");
        fireEvent.click(await screen.findByRole("menuitem", { name: "Atur act-as" }));

        expect((await screen.findByRole("dialog", { name: "Atur act-as" })).textContent).toBe("sari@example.test");
    });

    it("hides the badge column and Atur act-as from an admin who is not a system account (AC28)", async () => {
        state.users = [row("a1", "sari@example.test", { can_act_as: true, has_act_as_grant: null })];

        renderPage(ADMIN);

        expect(screen.queryByRole("columnheader", { name: "ACT-AS" })).toBeNull();
        openRowMenu("sari@example.test");
        await screen.findByRole("menuitem", { name: "Edit Profil" });
        expect(screen.queryByRole("menuitem", { name: "Atur act-as" })).toBeNull();
    });

    it("keeps the full view for a caller with user:read: no target table", () => {
        renderPage(GRANTEE_WITH_READ);

        expect(screen.getByRole("columnheader", { name: "EMAIL" })).toBeTruthy();
        expect(screen.queryByRole("columnheader", { name: "Divisi" })).toBeNull();
    });
});

describe("Manage User target view (AC25)", () => {
    const TARGET = {
        id: "7b0b8f0e-6f43-4a53-9d0a-1f2f4a1f0c11",
        email: "sari@example.test",
        name: "Sari Dewi",
        role_name: "Keuangan - Staff",
        division_name: "Keuangan",
    };

    it("renders the target table with Nama, Email, Jabatan, and Divisi, and no create or filter controls", () => {
        state.targets = { data: { items: [TARGET], total: 1, page: 1, take: 20, query: { page: 1, take: 20 } }, isLoading: false, isError: false };

        renderPage(GRANTEE_WITHOUT_READ);

        for (const header of ["Nama", "Email", "Jabatan", "Divisi"]) {
            expect(screen.getByRole("columnheader", { name: header })).toBeTruthy();
        }
        expect(screen.getByText("Sari Dewi")).toBeTruthy();
        expect(screen.getByText("Keuangan - Staff")).toBeTruthy();
        expect(screen.queryByRole("button", { name: /Tambah User/ })).toBeNull();
        expect(screen.queryByText("Semua Status")).toBeNull();
    });

    it("offers Act-as in the row menu", async () => {
        state.targets = { data: { items: [TARGET], total: 1, page: 1, take: 20, query: { page: 1, take: 20 } }, isLoading: false, isError: false };

        renderPage(GRANTEE_WITHOUT_READ);
        openRowMenu("sari@example.test");

        expect(await screen.findByRole("menuitem", { name: /^Act-as$/ })).toBeTruthy();
    });

    it("opens the Mulai act-as confirm for the chosen target (AC25)", async () => {
        state.targets = { data: { items: [TARGET], total: 1, page: 1, take: 20, query: { page: 1, take: 20 } }, isLoading: false, isError: false };

        renderPage(GRANTEE_WITHOUT_READ);
        openRowMenu("sari@example.test");
        fireEvent.click(await screen.findByRole("menuitem", { name: /^Act-as$/ }));

        expect((await screen.findByRole("dialog", { name: "Mulai act-as" })).textContent).toBe(`${TARGET.id}|sari@example.test|Sari Dewi`);
    });

    it("shows the empty state when no account is eligible", () => {
        state.targets = { data: { items: [], total: 0, page: 1, take: 20, query: { page: 1, take: 20 } }, isLoading: false, isError: false };

        renderPage(GRANTEE_WITHOUT_READ);

        expect(screen.getByText("Belum ada akun yang dapat Anda act-as.")).toBeTruthy();
    });

    it("shows another empty text for a search without a match", () => {
        state.search = "zzz";
        state.targets = { data: { items: [], total: 0, page: 1, take: 20, query: { page: 1, take: 20 } }, isLoading: false, isError: false };

        renderPage(GRANTEE_WITHOUT_READ);

        expect(screen.getByText("Tidak ada akun yang cocok dengan pencarian.")).toBeTruthy();
    });

    it("shows a skeleton while the targets load", () => {
        state.targets = { data: undefined, isLoading: true, isError: false };

        const { container } = renderPage(GRANTEE_WITHOUT_READ);

        // `TableSkeleton` is a table of skeleton cells; the old placeholder was one `h-64` block.
        expect(container.querySelectorAll("table tbody [data-slot='skeleton']").length).toBeGreaterThan(0);
        expect(container.querySelector(".h-64")).toBeNull();
    });

    it("shows an error alert when the targets fail to load", () => {
        state.targets = { data: undefined, isLoading: false, isError: true };

        renderPage(GRANTEE_WITHOUT_READ);

        expect(screen.getByRole("alert").textContent).toContain("Daftar akun tidak dapat dimuat");
    });
});
