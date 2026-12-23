/** @vitest-environment jsdom */
// L230: every row of the Elements table and every line of the permission matrix of `docs/modules/rbac/ui.md`
// (Delta: company access scope) is checked against its component. The row name comes first in each test name.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { apiPathAllows } from "@/lib/api-paths";
import type { ResponseDivisionTreeNodeDTO, ResponsePositionDTO, ResponseRoleDTO } from "@/lib/contract-types";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

class ResizeObserverMock {
    observe() {}
    unobserve() {}
    disconnect() {}
}
globalThis.ResizeObserver = ResizeObserverMock;
Element.prototype.scrollIntoView ??= () => undefined;

const ROLE_ID = "00000000-0000-4000-8000-000000000002";
const DIVISION_ID = "00000000-0000-4000-8000-000000000001";
const NOW = "2026-01-01T00:00:00.000Z";
const ROLE: ResponseRoleDTO = {
    id: ROLE_ID,
    slug: "operasional-staff",
    name: "Operasional · Staff",
    division: { id: DIVISION_ID, name: "Operasional", slug: "operasional" },
    position: { id: "00000000-0000-4000-8000-000000000003", name: "Staff", slug: "staff", rank: 3, is_system: false, is_cross_division: false },
    permissions: [],
    account_count: 3,
    created_at: NOW,
    updated_at: NOW,
};
const NODE: ResponseDivisionTreeNodeDTO = {
    id: DIVISION_ID,
    name: "Operasional",
    slug: "operasional",
    parent_id: null,
    children: [],
    roles: [],
} as ResponseDivisionTreeNodeDTO;
const POSITION = {
    id: "00000000-0000-4000-8000-000000000003",
    slug: "staff",
    name: "Staff",
    rank: 3,
    is_system: false,
    is_cross_division: false,
    role_count: 0,
    created_at: NOW,
    updated_at: NOW,
} as ResponsePositionDTO;
const ACCOUNT = {
    id: "00000000-0000-4000-8000-000000000101",
    email: "akun1@example.test",
    first_name: "Akun1",
    last_name: null,
    role: { id: ROLE_ID, name: ROLE.name },
    company_access: { all: false, count: 2 },
};

const hooks = vi.hoisted(() => ({ accounts: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() } }));

vi.mock("@dnd-kit/sortable", () => ({
    useSortable: () => ({
        attributes: {},
        listeners: {},
        setNodeRef: () => undefined,
        setActivatorNodeRef: () => undefined,
        transform: null,
        transition: undefined,
        isDragging: false,
    }),
}));
vi.mock("@/features/rbac/account/use.account", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/rbac/account/use.account")>()),
    useRbacAccounts: () => hooks.accounts,
    useActionRbacAccount: () => ({ assignRole: { mutate: vi.fn(), isPending: false } }),
    useAccountCompanies: () => ({ data: undefined, isLoading: true, error: null, refetch: vi.fn() }),
}));
vi.mock("@/features/rbac/division/use.division", () => ({
    useFormDivision: () => ({ update: { mutate: vi.fn(), isPending: false } }),
    useActionDivision: () => ({ hide: { mutateAsync: vi.fn() }, hardDelete: { mutateAsync: vi.fn() } }),
}));
vi.mock("@/features/rbac/role/use.role", () => ({
    useRole: () => ({ role: ROLE, isLoading: false, isError: false, refetch: vi.fn() }),
    useActionRole: () => ({ remove: { mutateAsync: vi.fn() } }),
    useFormRole: () => ({ create: { mutateAsync: vi.fn(), isPending: false } }),
}));
vi.mock("@/features/rbac/position/use.position", () => ({
    useFormPosition: () => ({ update: { mutate: vi.fn(), isPending: false } }),
    useActionPosition: () => ({ remove: { mutateAsync: vi.fn() } }),
}));
vi.mock("@/features/rbac/role/components/permissions-dialog", () => ({ PermissionsDialog: () => null }));
vi.mock("@/features/rbac/division/components/division-create-dialog", () => ({ DivisionCreateDialog: () => null }));
vi.mock("@/features/rbac/position/components/position-rename-dialog", () => ({ PositionRenameDialog: () => null }));
vi.mock("@/features/rbac/position/components/position-picker", () => ({ PositionPicker: () => <p>Pilih posisi</p> }));

import { DivisionSheet } from "@/features/rbac/division/components/division-sheet";
import { OrgChartToolbar } from "@/features/rbac/division/components/org-chart-toolbar";
import { RankItem } from "@/features/rbac/position/components/rank-item";
import { rbacAccess } from "@/features/rbac/rbac-access";
import { RoleAccountSection } from "@/features/rbac/role/components/role-account-section";
import { RoleSheet } from "@/features/rbac/role/components/role-sheet";

const { divisionManage, positionManage, roleManage, accountAssign } = PERMISSIONS.system;
const allKey = PERMISSIONS.company.accessAll;

function withActor(permissions: PermissionKey[], ui: ReactNode) {
    const store = createStore();
    store.set(currentUserAtom, {
        id: "actor",
        email: "admin@example.test",
        status: "ACTIVE",
        role: "operasional-staff",
        permissions,
        is_system: false,
        profile: { first_name: "Admin", last_name: null, photo: null },
    });
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>{ui}</JotaiProvider>
        </QueryClientProvider>,
    );
}

afterEach(() => {
    cleanup();
    hooks.accounts.data = undefined;
});

const toolbar = (
    <OrgChartToolbar
        search=""
        onSearchChange={() => undefined}
        canSearchAccounts={false}
        allCollapsed={false}
        collapseDisabled={false}
        onToggleCollapseAll={() => undefined}
        onCreateRoot={() => undefined}
    />
);
const divisionSheet = <DivisionSheet tree={[NODE]} divisionId={DIVISION_ID} onClose={() => undefined} onSelectRole={() => undefined} />;
const roleSheet = <RoleSheet tree={[NODE]} roleId={ROLE_ID} onClose={() => undefined} />;
const rankItem = <ul><RankItem position={POSITION} rank={3} canReorder /></ul>;

describe("Elements: Tambah, Ubah, Sembunyikan, Hapus Divisi (AC-R6)", () => {
    it("Tambah Divisi puncak: needs divisionManage and the all-key", () => {
        withActor([divisionManage], toolbar);
        expect(screen.queryByRole("button", { name: /Divisi puncak/ })).toBeNull();
        cleanup();
        withActor([divisionManage, allKey], toolbar);
        expect(screen.getByRole("button", { name: /Divisi puncak/ })).toBeTruthy();
    });

    it("Ubah, Tambah sub-divisi, Sembunyikan, Hapus: shown with divisionManage and the all-key", () => {
        withActor([divisionManage, allKey], divisionSheet);
        expect(screen.getByRole("button", { name: "Simpan perubahan" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Tambah sub-divisi" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Sembunyikan" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Hapus permanen" })).toBeTruthy();
    });

    it("Ubah, Tambah sub-divisi, Sembunyikan, Hapus: hidden without the all-key, and the name stays plain text", () => {
        withActor([divisionManage], divisionSheet);
        expect(screen.queryByRole("button", { name: "Simpan perubahan" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Tambah sub-divisi" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Sembunyikan" })).toBeNull();
        expect(screen.queryByRole("button", { name: "Hapus permanen" })).toBeNull();
        expect(screen.getByText("Nama")).toBeTruthy();
    });

    it("endpoints: POST /rbac/divisions, PATCH /rbac/divisions/{id}, PATCH visibility, DELETE hard exist in the BFF allowlist", () => {
        expect(apiPathAllows("/api/app/rbac/divisions", "post")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/divisions/{id}", "patch")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/divisions/{id}/visibility", "patch")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/divisions/{id}/hard", "delete")).toBe(true);
    });
});

describe("Elements: Tambah, Ubah, Urutkan, Hapus Posisi (AC-R6)", () => {
    it("Ubah and Hapus Posisi: shown with positionManage and the all-key", () => {
        withActor([positionManage, allKey], rankItem);
        expect(screen.getByRole("button", { name: /Ubah nama posisi Staff/ })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Hapus posisi Staff" })).toBeTruthy();
    });

    it("Ubah and Hapus Posisi: hidden without the all-key", () => {
        withActor([positionManage], rankItem);
        expect(screen.queryByRole("button", { name: /Ubah nama posisi/ })).toBeNull();
        expect(screen.queryByRole("button", { name: /Hapus posisi/ })).toBeNull();
    });

    it("Tambah and Urutkan Posisi: reorder and create follow rbacAccess (the RankPanel reads them)", () => {
        expect(rbacAccess([positionManage], false)).toMatchObject({ canManagePosition: false, canCreatePosition: false });
        expect(rbacAccess([positionManage, allKey], false)).toMatchObject({ canManagePosition: true, canCreatePosition: true });
        // POST /rbac/positions also takes roleManage; the all-key is still needed on top.
        expect(rbacAccess([roleManage, allKey], false).canCreatePosition).toBe(true);
        expect(rbacAccess([roleManage], false).canCreatePosition).toBe(false);
    });

    it("endpoints: POST, PUT order, PATCH, DELETE of /rbac/positions exist in the BFF allowlist", () => {
        expect(apiPathAllows("/api/app/rbac/positions", "post")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/positions/order", "put")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/positions/{id}", "patch")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/positions/{id}", "delete")).toBe(true);
    });
});

describe("Elements: Tambah Jabatan, Hapus Jabatan, Atur Izin (AC-R5)", () => {
    it("Tambah Jabatan: the position picker of a division needs roleManage and the all-key", () => {
        withActor([roleManage], divisionSheet);
        expect(screen.queryByText("Pilih posisi")).toBeNull();
        cleanup();
        withActor([roleManage, allKey], divisionSheet);
        expect(screen.getByText("Pilih posisi")).toBeTruthy();
    });

    it("Atur Izin and Hapus Jabatan: shown with roleManage and the all-key", () => {
        withActor([roleManage, allKey], roleSheet);
        expect(screen.getByRole("button", { name: /Atur hak akses/ })).toBeTruthy();
        expect(screen.getByRole("button", { name: /Hapus Jabatan|Hapus/ })).toBeTruthy();
    });

    it("Atur Izin and Hapus Jabatan: hidden without the all-key", () => {
        withActor([roleManage], roleSheet);
        expect(screen.queryByRole("button", { name: /Atur hak akses/ })).toBeNull();
        expect(screen.queryByRole("button", { name: /Hapus/ })).toBeNull();
    });

    it("endpoints: POST/DELETE /rbac/roles and PUT /rbac/roles/{id}/permissions exist in the BFF allowlist", () => {
        expect(apiPathAllows("/api/app/rbac/roles", "post")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/roles/{id}", "delete")).toBe(true);
        expect(apiPathAllows("/api/app/rbac/roles/{id}/permissions", "put")).toBe(true);
    });
});

describe("Elements: Akun section rows, account count, assign (AC-R2, AC-R4, AC-R7)", () => {
    it("Akun section rows: show email and company_all/company_count for a holder of accountAssign", () => {
        hooks.accounts.data = { items: [ACCOUNT], total: 1 };
        withActor([accountAssign], <RoleAccountSection role={ROLE} />);
        expect(screen.getByText("akun1@example.test")).toBeTruthy();
        expect(screen.getByText("2 perusahaan")).toBeTruthy();
        expect(apiPathAllows("/api/app/rbac/accounts", "get")).toBe(true);
    });

    it("Account count in a Jabatan row: a reader without accountAssign sees account_count", () => {
        withActor([roleManage], roleSheet);
        expect(screen.getByText(/akun memegang jabatan ini/)).toBeTruthy();
        expect(screen.getByText("3", { selector: "span" })).toBeTruthy();
        expect(apiPathAllows("/api/app/rbac/roles", "get")).toBe(true);
    });

    it("Assign Jabatan to an account: stays with accountAssign and no all-key", () => {
        hooks.accounts.data = { items: [ACCOUNT], total: 1 };
        withActor([accountAssign], <RoleAccountSection role={ROLE} />);
        expect(screen.getByRole("button", { name: "Aksi" })).toBeTruthy();
        expect(apiPathAllows("/api/app/rbac/accounts/{id}/role", "patch")).toBe(true);
    });
});

describe("Permission matrix (rbac/ui.md): company administrator versus group administrator", () => {
    const companyAdmin = [divisionManage, positionManage, roleManage, accountAssign];
    const groupAdmin = [...companyAdmin, allKey];

    it("read chart, Jabatan, positions: allow for both", () => {
        expect(rbacAccess(companyAdmin, false)).toMatchObject({ canView: true, showRankTab: true });
        expect(rbacAccess(groupAdmin, false)).toMatchObject({ canView: true, showRankTab: true });
    });

    it("write division, position, Jabatan, permissions: deny (hidden) for the company administrator, allow for the group administrator", () => {
        expect(rbacAccess(companyAdmin, false)).toMatchObject({
            canManageDivision: false,
            canManagePosition: false,
            canCreatePosition: false,
            canManageRole: false,
            chartReadOnly: true,
        });
        expect(rbacAccess(groupAdmin, false)).toMatchObject({
            canManageDivision: true,
            canManagePosition: true,
            canCreatePosition: true,
            canManageRole: true,
            chartReadOnly: false,
        });
    });

    it("assign a Jabatan and set the company list of an account: allow for both", () => {
        expect(rbacAccess(companyAdmin, false).canAssignAccount).toBe(true);
        expect(rbacAccess(groupAdmin, false).canAssignAccount).toBe(true);
        expect(apiPathAllows("/api/app/rbac/accounts/{id}/companies", "put")).toBe(true);
    });
});
