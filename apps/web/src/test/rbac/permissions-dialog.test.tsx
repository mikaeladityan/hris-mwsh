// @vitest-environment jsdom
import { beforeEach, describe, expect, test, vi } from "vitest";
import { useMemo, useState } from "react";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ResponseRoleDTO } from "@hris/shared/rbac/role/role.schema";
import { PermissionsDialog } from "@/features/rbac/role/components/permissions-dialog";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissionEditor } from "@/features/rbac/role/use.permission-editor";

// The copy picker (cmdk) observes its list size.
class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverMock;

vi.mock("@/features/rbac/role/use.permission-editor", () => ({ usePermissionEditor: vi.fn() }));

// The delegation tests run the real editor hook on top of fake services (FQ03: mock the layer below).
const services = vi.hoisted(() => ({
    catalog: vi.fn(),
    detail: vi.fn(),
    updatePermissions: vi.fn(),
    roleList: vi.fn(),
    divisionTree: vi.fn(),
}));
vi.mock("@/features/rbac/permission/permission.service", () => ({ list: (...args: unknown[]) => services.catalog(...args) }));
vi.mock("@/features/rbac/division/division.service", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/rbac/division/division.service")>()),
    tree: (...args: unknown[]) => services.divisionTree(...args),
}));
vi.mock("@/features/rbac/role/role.service", () => ({
    detail: (...args: unknown[]) => services.detail(...args),
    list: (...args: unknown[]) => services.roleList(...args),
    updatePermissions: (...args: unknown[]) => services.updatePermissions(...args),
    create: vi.fn(),
    remove: vi.fn(),
}));

const ROLE_ID = "00000000-0000-4000-8000-000000000002";
const MANAGE = "system:role:manage";
const DIVISION_MANAGE = "system:division:manage";
const USER_READ = "user:read";
const USER_DELETE = "user:delete";
const NOW = new Date("2026-01-01");
const role: ResponseRoleDTO = {
    id: ROLE_ID,
    slug: "operasional-staff",
    name: "Operasional · Staff",
    division: { id: "00000000-0000-4000-8000-000000000001", name: "Operasional", slug: "operasional" },
    position: { id: "00000000-0000-4000-8000-000000000003", name: "Staff", slug: "staff", rank: 3, is_system: false, is_cross_division: false },
    permissions: [MANAGE, DIVISION_MANAGE],
    account_count: 1,
    created_at: NOW,
    updated_at: NOW,
};
const baseCatalog = [
    { key: MANAGE, description: "Kelola jabatan", module: "system" },
    { key: DIVISION_MANAGE, description: "Kelola divisi", module: "system" },
    { key: USER_READ, description: "Lihat daftar user", module: "user" },
    { key: USER_DELETE, description: "Hapus user", module: "user" },
];
const viewer = { permissions: [MANAGE, USER_READ], is_system: false };
let latestMutate: ReturnType<typeof vi.fn>;
// #111: per-test overrides of the editor state the dialog shows.
const editorState = {
    autoAdded: [] as string[],
    pendingClear: null as { key: string; dependents: string[] } | null,
    confirmClear: vi.fn(),
    cancelClear: vi.fn(),
};

function viewerAccount() {
    return {
        id: "account-1",
        email: "staff@example.com",
        status: "ACTIVE" as const,
        role: "operasional-staff",
        permissions: viewer.permissions,
        is_system: viewer.is_system,
        profile: { first_name: "Staff", last_name: null, photo: null },
    };
}

function renderDialog({ targetRole = role }: { targetRole?: ResponseRoleDTO } = {}) {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const store = createStore();
    store.set(currentUserAtom, viewerAccount());
    return render(
        <JotaiProvider store={store}>
            <QueryClientProvider client={queryClient}>
                <PermissionsDialog open onOpenChange={() => {}} role={targetRole} />
            </QueryClientProvider>
        </JotaiProvider>,
    );
}

describe("PermissionsDialog", () => {
    beforeEach(() => {
        vi.clearAllMocks();
        editorState.autoAdded = [];
        editorState.pendingClear = null;
        services.updatePermissions.mockReset();
        services.roleList.mockReset().mockResolvedValue({ items: [], meta: { total: 0 } });
        services.divisionTree.mockReset().mockResolvedValue([]);
        viewer.permissions = [MANAGE, USER_READ];
        viewer.is_system = false;
        vi.mocked(usePermissionEditor).mockImplementation(({ onSaved }) => {
            const [selected, setSelected] = useState(() => new Set(role.permissions));
            const initial = useMemo(() => new Set(role.permissions), []);
            const [activeScope, setActiveScope] = useState("all");
            const [search, setSearch] = useState("");
            const toggleScope = (keys: readonly string[]) => setSelected((current) => {
                const next = new Set(current);
                const allOn = keys.length > 0 && keys.every((key) => next.has(key));
                keys.forEach((key) => (allOn ? next.delete(key) : next.add(key)));
                return next;
            });
            const added = [...selected].filter((key) => !initial.has(key)).sort();
            const removed = [...initial].filter((key) => !selected.has(key)).sort();
            const mutate = vi.fn((_payload: unknown, options?: { onSuccess?: () => void }) => options?.onSuccess?.());
            latestMutate = mutate;
            return {
                catalog: baseCatalog,
                detail: role,
                selected,
                initial,
                activeScope,
                setActiveScope,
                search,
                setSearch,
                toggleScope,
                diff: { added, removed },
                isInitialized: true,
                isLoading: false,
                isFetching: false,
                isError: false,
                error: null,
                retry: vi.fn(),
                canSave: added.length > 0 || removed.length > 0,
                save: () => {
                    mutate({ id: role.id, body: { permissions: [...selected] } }, { onSuccess: onSaved });
                },
                updatePermissions: { mutate, isPending: false },
                copyFrom: vi.fn(),
                copiedFrom: null,
                isCopying: false,
                setScopeLevel: vi.fn(),
                undelegableAdded: [],
                toggleKey: (key: string) => toggleScope([key]),
                autoAdded: editorState.autoAdded,
                pendingClear: editorState.pendingClear,
                confirmClear: editorState.confirmClear,
                cancelClear: editorState.cancelClear,
            } as never;
        });
    });

    test("uses accessible group and permission controls", async () => {
        renderDialog();
        const divisionCheckbox = await screen.findByRole("checkbox", { name: /Kelola divisi/i });
        expect(screen.getByRole("button", { name: "Batalkan pilihan" })).toBeDefined();
        expect(divisionCheckbox.hasAttribute("disabled")).toBe(false);
    });

    test("shows one section per scope", async () => {
        renderDialog();
        const section = await screen.findByRole("region", { name: "User" });
        expect(within(section).getByRole("checkbox", { name: /Lihat daftar user/ })).toBeDefined();
        expect(screen.getByRole("region", { name: "System — Management" })).toBeDefined();
    });

    test("requires explicit confirmation only when removing own role-manage permission", async () => {
        renderDialog();
        const manageCheckbox = await screen.findByRole("checkbox", { name: /Kelola jabatan/i });
        await waitFor(() => expect(manageCheckbox.getAttribute("data-state")).toBe("checked"));

        fireEvent.click(manageCheckbox);
        fireEvent.click(screen.getByRole("button", { name: "Simpan Hak Akses" }));

        expect(await screen.findByRole("dialog", { name: "Konfirmasi Kehilangan Akses" })).toBeDefined();
        expect(latestMutate).not.toHaveBeenCalled();
        fireEvent.click(screen.getByRole("button", { name: "Batal" }));
        expect(latestMutate).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole("button", { name: "Simpan Hak Akses" }));
        fireEvent.click(await screen.findByRole("button", { name: "Tetap Simpan" }));
        expect(latestMutate).toHaveBeenCalledWith(
            { id: ROLE_ID, body: { permissions: [DIVISION_MANAGE] } },
            expect.any(Object),
        );
    });

    test("saves other permission changes without lockout confirmation", async () => {
        renderDialog();
        const divisionCheckbox = await screen.findByRole("checkbox", { name: /Kelola divisi/i });
        await waitFor(() => expect(divisionCheckbox.getAttribute("data-state")).toBe("checked"));

        fireEvent.click(divisionCheckbox);
        fireEvent.click(screen.getByRole("button", { name: "Simpan Hak Akses" }));

        expect(screen.queryByRole("dialog", { name: "Konfirmasi Kehilangan Akses" })).toBeNull();
        expect(latestMutate).toHaveBeenCalledWith(
            { id: ROLE_ID, body: { permissions: [MANAGE] } },
            expect.any(Object),
        );
    });

    test("lists automatically added keys after a selection (#111 BR3)", async () => {
        editorState.autoAdded = [DIVISION_MANAGE];
        renderDialog();
        const notice = await screen.findByText(/Ditambahkan otomatis:/);
        expect(notice.textContent).toBe("Ditambahkan otomatis: Kelola divisi");
    });

    test("asks to confirm a clear that removes dependents, then calls confirm or cancel (#111 BR4)", async () => {
        editorState.pendingClear = { key: MANAGE, dependents: [DIVISION_MANAGE] };
        renderDialog();
        // Two Radix dialogs are open (editor and confirm); jsdom reports both as aria-hidden while focus moves.
        const title = await screen.findByText("Hapus izin yang dibutuhkan");
        const dialog = title.closest("[role='dialog']") as HTMLElement;
        expect(dialog.textContent).toContain("Kelola divisi");
        fireEvent.click(within(dialog).getByRole("button", { name: "Hapus semuanya", hidden: true }));
        expect(editorState.confirmClear).toHaveBeenCalledTimes(1);
    });

    describe("delegation with the real editor hook (BR5, QA Q8)", () => {
        const open = async (held: string[], viewerPerms: string[] = [], isSystem = false) => {
            const real = await vi.importActual<typeof import("@/features/rbac/role/use.permission-editor")>("@/features/rbac/role/use.permission-editor");
            vi.mocked(usePermissionEditor).mockImplementation(real.usePermissionEditor);
            services.catalog.mockResolvedValue(baseCatalog);
            services.detail.mockResolvedValue({ ...role, permissions: held });
            services.updatePermissions.mockResolvedValue({ ...role, permissions: held });
            // The actor holds MANAGE and DIVISION_MANAGE: only the user keys are under test.
            viewer.permissions = [MANAGE, DIVISION_MANAGE, ...viewerPerms];
            viewer.is_system = isSystem;
            renderDialog();
            return screen.findByRole("region", { name: "User" });
        };
        const saveButton = () => screen.getByRole("button", { name: "Simpan Hak Akses" });

        test("blocks Simpan while an added key cannot be delegated, and names the key", async () => {
            const section = await open([MANAGE, DIVISION_MANAGE], [USER_READ]);
            fireEvent.click(within(section).getByRole("checkbox", { name: /Hapus user/ }));
            const notice = await screen.findByText(/Tidak bisa disimpan/);
            expect(notice.textContent).toContain("Hapus user");
            expect(notice.textContent).not.toContain("Lihat daftar user");
            expect(saveButton().hasAttribute("disabled")).toBe(true);
            expect(within(section).getAllByText("Tidak bisa didelegasikan")).toHaveLength(1);

            fireEvent.click(within(section).getByRole("checkbox", { name: /Hapus user/ }));
            await waitFor(() => expect(screen.queryByText(/Tidak bisa disimpan/)).toBeNull());
        });

        test("a saved key the actor cannot delegate does not block Simpan: the server checks only added keys", async () => {
            await open([MANAGE, DIVISION_MANAGE, USER_READ, USER_DELETE], [USER_READ]);
            await screen.findByRole("checkbox", { name: /Hapus user/ });
            fireEvent.click(screen.getByRole("checkbox", { name: /Kelola divisi/ }));
            await waitFor(() => expect(saveButton().hasAttribute("disabled")).toBe(false));
            expect(screen.queryByText(/Tidak bisa disimpan/)).toBeNull();
        });

        test("a system position with no keys is not blocked", async () => {
            await open([MANAGE, DIVISION_MANAGE, USER_READ, USER_DELETE], [], true);
            await screen.findByRole("checkbox", { name: /Hapus user/ });
            expect(screen.queryByText("Tidak bisa didelegasikan")).toBeNull();
        });
    });
});
