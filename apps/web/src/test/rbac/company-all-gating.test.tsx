/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";
import type { ResponsePositionDTO } from "@/lib/contract-types";

// The heavy children and the reads are fakes; the permission gates, `rbacAccess`, and `<Can>` are the real ones.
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
vi.mock("@/features/rbac/division/use.division", () => ({
    useDivisionTree: () => ({ tree: [], isLoading: false, isError: false, refetch: vi.fn() }),
}));
vi.mock("@/features/rbac/account/use.account", () => ({
    useRbacAccounts: () => ({ data: undefined }),
}));
vi.mock("@/features/rbac/position/use.position", () => ({
    useFormPosition: () => ({ update: { mutate: vi.fn(), isPending: false } }),
    useActionPosition: () => ({ remove: { mutateAsync: vi.fn() } }),
}));
vi.mock("@/features/rbac/division/components/division-sheet", () => ({ DivisionSheet: () => null }));
vi.mock("@/features/rbac/role/components/role-sheet", () => ({ RoleSheet: () => null }));
vi.mock("@/features/rbac/division/components/division-create-dialog", () => ({ DivisionCreateDialog: () => null }));
vi.mock("@/features/rbac/division/components/hidden-division-list", () => ({ HiddenDivisionList: () => null }));
vi.mock("@/features/rbac/position/components/position-rename-dialog", () => ({ PositionRenameDialog: () => null }));

import { OrgChartPanel } from "@/features/rbac/division/components/org-chart-panel";
import { OrgChartToolbar } from "@/features/rbac/division/components/org-chart-toolbar";
import { RankItem } from "@/features/rbac/position/components/rank-item";
import { rbacAccess } from "@/features/rbac/rbac-access";

const { divisionManage, positionManage, roleManage } = PERMISSIONS.system;
const allKey = PERMISSIONS.company.accessAll;
const NOTICE = "Perubahan struktur dan hak akses berlaku untuk semua perusahaan. Hubungi administrator grup.";

const POSITION: ResponsePositionDTO = {
    id: "00000000-0000-4000-8000-000000000003",
    slug: "staff",
    name: "Staff",
    rank: 3,
    is_system: false,
    is_cross_division: false,
    role_count: 0,
    created_at: "2026-01-01T00:00:00.000Z",
    updated_at: "2026-01-01T00:00:00.000Z",
} as ResponsePositionDTO;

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

afterEach(() => cleanup());

describe("AC-R6: division write controls need company:access:all", () => {
    it("hides Divisi puncak from a division:manage holder without the all-key", () => {
        withActor([divisionManage], toolbar);
        expect(screen.queryByRole("button", { name: /Divisi puncak/ })).toBeNull();
    });

    it("shows Divisi puncak to a division:manage holder with the all-key", () => {
        withActor([divisionManage, allKey], toolbar);
        expect(screen.getByRole("button", { name: /Divisi puncak/ })).toBeTruthy();
    });

    it("hides Divisi puncak from a holder of the all-key alone (no manage key)", () => {
        withActor([allKey], toolbar);
        expect(screen.queryByRole("button", { name: /Divisi puncak/ })).toBeNull();
    });
});

describe("AC-R6: position write controls need company:access:all", () => {
    it("hides rename, cross-division, and delete from a position:manage holder without the all-key", () => {
        withActor([positionManage], <ul><RankItem position={POSITION} rank={3} canReorder={false} /></ul>);
        expect(screen.queryByRole("button", { name: /Ubah nama posisi/ })).toBeNull();
        expect(screen.queryByRole("switch")).toBeNull();
        expect(screen.queryByRole("button", { name: /Hapus posisi/ })).toBeNull();
    });

    it("shows rename, cross-division, and delete to a position:manage holder with the all-key", () => {
        withActor([positionManage, allKey], <ul><RankItem position={POSITION} rank={3} canReorder /></ul>);
        expect(screen.getByRole("button", { name: /Ubah nama posisi Staff/ })).toBeTruthy();
        expect(screen.getByRole("switch")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Hapus posisi Staff" })).toBeTruthy();
    });
});

describe("AC-R5: the notice on /settings explains the hidden controls (rbac/ui.md)", () => {
    const panel = (permissions: PermissionKey[]) => <OrgChartPanel access={rbacAccess(permissions, false)} />;

    it("shows the notice to a role:manage holder without the all-key, instead of the generic read-only line", () => {
        withActor([roleManage], panel([roleManage]));
        expect(screen.getByText(NOTICE)).toBeTruthy();
        expect(screen.queryByText(/Mode lihat/)).toBeNull();
    });

    it("shows no notice to a holder of the manage key and the all-key", () => {
        withActor([roleManage, allKey], panel([roleManage, allKey]));
        expect(screen.queryByText(NOTICE)).toBeNull();
    });

    it("shows no notice to an account:assign-only holder, who holds no manage key", () => {
        withActor([PERMISSIONS.system.accountAssign], panel([PERMISSIONS.system.accountAssign]));
        expect(screen.queryByText(NOTICE)).toBeNull();
        expect(screen.getByText(/Mode lihat/)).toBeTruthy();
    });
});
