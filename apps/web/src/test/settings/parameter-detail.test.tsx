/** @vitest-environment jsdom */
import { fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import type { ResponseSettingsParameterDetailDTO, ResponseSettingsVersionDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";

const hooks = vi.hoisted(() => ({
    detail: { data: undefined as unknown, isLoading: false, isError: false, refetch: vi.fn() },
    versions: {
        data: undefined as unknown, isLoading: false, isError: false, isFetching: false,
        hasNextPage: false, isFetchingNextPage: false, fetchNextPage: vi.fn(), refetch: vi.fn(),
    },
    history: {
        data: undefined as unknown, isLoading: false, isError: false, isFetching: false,
        hasNextPage: false, isFetchingNextPage: false, fetchNextPage: vi.fn(), refetch: vi.fn(),
    },
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    // The rest props carry the role and handlers that a Radix `asChild` parent injects.
    Link: ({ children, to, params: _params, ...rest }: { children: React.ReactNode; to: string; params?: unknown }) => (
        <a href={to} {...rest}>
            {children}
        </a>
    ),
}));
// The reads are fakes; the cancel hook is the real one (nothing is sent in this suite).
vi.mock("@/features/settings/parameter/use.parameter", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/parameter/use.parameter")>()),
    useParameterDetail: () => hooks.detail,
    useParameterVersions: () => hooks.versions,
    useParameterHistory: () => hooks.history,
}));
vi.mock("@/features/settings/scope-target/use.scope-target", () => ({
    useScopeTargets: () => ({ data: { pages: [] }, isLoading: false, hasNextPage: false, fetchNextPage: vi.fn() }),
}));

import { ParameterDetail } from "@/features/settings/parameter/components/parameter-detail";

const DETAIL: ResponseSettingsParameterDetailDTO = {
    key: "test.max_items",
    name: "Maksimum item",
    description: null,
    owner_module: "test",
    value_type: "integer",
    unit: "buah",
    limits: { minimum: 1, maximum: 10 },
    sensitive: false,
    scope_levels: ["global", "company", "division"],
    value_schema: { type: "integer", minimum: 1, maximum: 10 },
    earliest_effective_from: "2026-12-23",
};

const version = (patch: Partial<ResponseSettingsVersionDTO>): ResponseSettingsVersionDTO => ({
    id: "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f",
    parameter_key: "test.max_items",
    scope: { level: "company", id: "5f1d6a8e-1a2b-4c3d-8e4f-5a6b7c8d9e0f", name: "Perusahaan A", company_name: null },
    value: 8,
    effective_from: "2027-04-01",
    effective_to: null,
    status: "scheduled",
    created_by: { id: "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d", name: "Maker" },
    pending_change_id: null,
    created_at: "2026-12-22T01:00:00.000Z",
    updated_at: "2026-12-22T01:00:00.000Z",
    ...patch,
});

const user = (permissions: string[]): AuthUser => ({
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
const READER = [PERMISSIONS.settings.read];
const MAKER = [PERMISSIONS.settings.read, PERMISSIONS.settings.manage];
const GROUP_MAKER = [...MAKER, PERMISSIONS.company.accessAll];

function renderDetail(permissions: string[], search: Record<string, unknown> = { section: "versions" }) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
    render(
        <JotaiProvider store={store}>
            <ParameterDetail paramKey="test.max_items" search={{ section: "versions", ...search }} onSearchChange={vi.fn()} />
        </JotaiProvider>,
    );
}

const pageOf = (items: ResponseSettingsVersionDTO[]) => ({ pages: [{ items, page: 1, take: 50, total: items.length }] });

beforeEach(() => {
    hooks.detail = { ...hooks.detail, data: DETAIL, isLoading: false, isError: false };
    hooks.versions = { ...hooks.versions, data: pageOf([version({})]), isLoading: false, isError: false };
    hooks.history = { ...hooks.history, data: pageOf([]), isLoading: false, isError: false };
});
afterEach(() => vi.clearAllMocks());

describe("Parameter detail", () => {
    it("shows the key facts and the versions with their formatted value and status", () => {
        renderDetail(READER);

        expect(screen.getByRole("heading", { name: /test\.max_items/ })).toBeTruthy();
        expect(screen.getByText("Perusahaan A")).toBeTruthy();
        expect(screen.getByText("8 buah")).toBeTruthy();
        expect(screen.getByText("Tanpa batas")).toBeTruthy();
        expect(screen.getByText("Terjadwal")).toBeTruthy();
    });

    it("shows + Tambah Versi only with settings:manage", () => {
        renderDetail(READER);
        expect(screen.queryByRole("link", { name: /Tambah Versi/ })).toBeNull();
    });

    it("links + Tambah Versi to the version form for a maker", () => {
        renderDetail(MAKER);
        expect(screen.getByRole("link", { name: /Tambah Versi/ }).getAttribute("href")).toBe(
            "/system-settings/parameters/$key/versions/new",
        );
    });

    it("offers Koreksi and Batalkan Versi for a scheduled version of a company scope", async () => {
        renderDetail(MAKER);

        fireEvent.keyDown(screen.getByRole("button", { name: "Aksi" }), { key: "Enter" });
        expect(await screen.findByRole("menuitem", { name: "Koreksi" })).toBeTruthy();
        expect(screen.getByRole("menuitem", { name: "Batalkan Versi" })).toBeTruthy();
    });

    it("has no row menu for an effective, ended, or pending version (BR11)", () => {
        hooks.versions = {
            ...hooks.versions,
            data: pageOf([
                version({ id: "a", status: "effective" }),
                version({ id: "b", status: "ended" }),
                version({ id: "c", pending_change_id: "6a5b4c3d-2e1f-4a0b-9c8d-7e6f5a4b3c2d" }),
            ]),
        };
        renderDetail(MAKER);

        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
        expect(screen.getByText("Menunggu persetujuan")).toBeTruthy();
    });

    it("hides the row menu of a division scope without company:access:all (AC33)", () => {
        hooks.versions = {
            ...hooks.versions,
            data: pageOf([version({ scope: { level: "division", id: "9d8c7b6a-5e4f-4a3b-8c2d-1e0f9a8b7c6d", name: "Keuangan", company_name: null } })]),
        };
        renderDetail(MAKER);
        expect(screen.queryByRole("button", { name: "Aksi" })).toBeNull();
    });

    it("keeps the row menu of a division scope with company:access:all", () => {
        hooks.versions = {
            ...hooks.versions,
            data: pageOf([version({ scope: { level: "division", id: "9d8c7b6a-5e4f-4a3b-8c2d-1e0f9a8b7c6d", name: "Keuangan", company_name: null } })]),
        };
        renderDetail(GROUP_MAKER);
        expect(screen.getByRole("button", { name: "Aksi" })).toBeTruthy();
    });

    it("shows the empty state of the versions with the action for a maker", () => {
        hooks.versions = { ...hooks.versions, data: pageOf([]) };
        renderDetail(MAKER);

        expect(screen.getByText("Belum ada versi")).toBeTruthy();
        expect(screen.getByText("Tambahkan versi pertama untuk parameter ini.")).toBeTruthy();
    });

    it("shows the change history on the Riwayat Perubahan tab", () => {
        hooks.history = {
            ...hooks.history,
            data: {
                pages: [
                    {
                        items: [
                            {
                                id: "h1", change_id: null, target_type: "parameter", target_key: "test.max_items", version_id: null,
                                action: "create",
                                scope: { level: "global", id: null, name: "Global", company_name: null },
                                old_value: null, new_value: 8, effective_from: "2027-04-01", effective_to: null,
                                reason: "Penyesuaian kebijakan",
                                maker: { id: "m1", name: "Maker", email: "maker@example.test" },
                                checker: null, created_at: "2026-12-22T01:00:00.000Z", decided_at: null,
                            },
                        ],
                        page: 1, take: 50, total: 1,
                    },
                ],
            },
        };
        renderDetail(READER, { section: "history" });

        expect(screen.getByText("Penyesuaian kebijakan")).toBeTruthy();
        expect(screen.getByText("Buat")).toBeTruthy();
    });

    it("shows Berlaku Sampai (Tanpa batas when empty) and Diputuskan in the history (ui.md Elements, review E2)", () => {
        const row = (id: string, effective_to: string | null, decided_at: string | null) => ({
            id, change_id: null, target_type: "parameter", target_key: "test.max_items", version_id: null,
            action: "create", scope: { level: "global", id: null, name: "Global", company_name: null },
            old_value: null, new_value: 8, effective_from: "2027-04-01", effective_to, reason: `alasan-${id}`,
            maker: { id: "m1", name: "Maker", email: "maker@example.test" },
            checker: null, created_at: "2026-12-22T01:00:00.000Z", decided_at,
        });
        hooks.history = {
            ...hooks.history,
            data: { pages: [{ items: [row("h1", null, null), row("h2", "2027-06-30", "2026-12-22T03:00:00.000Z")], page: 1, take: 50, total: 2 }] },
        };
        renderDetail(READER, { section: "history" });

        expect(screen.getByRole("columnheader", { name: "Berlaku Sampai" })).toBeTruthy();
        expect(screen.getByRole("columnheader", { name: "Diputuskan" })).toBeTruthy();
        expect(screen.getByText("Tanpa batas")).toBeTruthy();
        expect(screen.getByText(formatCalendarDate(new Date("2027-06-30")))).toBeTruthy();
        expect(screen.getByText(formatWib("2026-12-22T03:00:00.000Z"))).toBeTruthy();
    });

    it("shows the error state of the versions with Coba Lagi", () => {
        hooks.versions = { ...hooks.versions, data: undefined, isError: true };
        renderDetail(READER);

        fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
        expect(hooks.versions.refetch).toHaveBeenCalled();
    });

    describe("States per screen (ui.md)", () => {
        const skeletons = () => document.querySelectorAll('[data-slot="skeleton"]').length;

        it("shows the + Tambah Versi action in the empty Versi state for a settings:manage holder", () => {
            hooks.versions = { ...hooks.versions, data: pageOf([]) };
            renderDetail(MAKER);

            const empty = screen.getByText("Belum ada versi").parentElement as HTMLElement;
            expect(within(empty).getByRole("link", { name: /Tambah Versi/ }).getAttribute("href")).toBe(
                "/system-settings/parameters/$key/versions/new",
            );
        });

        it("shows no + Tambah Versi in the empty Versi state for a reader", () => {
            hooks.versions = { ...hooks.versions, data: pageOf([]) };
            renderDetail(READER);

            expect(screen.getByText("Belum ada versi")).toBeTruthy();
            expect(screen.queryByRole("link", { name: /Tambah Versi/ })).toBeNull();
            expect(screen.queryByRole("button", { name: /Tambah Versi/ })).toBeNull();
        });

        it("shows the table skeleton while the Versi tab loads", () => {
            hooks.versions = { ...hooks.versions, data: undefined, isLoading: true };
            renderDetail(READER);

            expect(skeletons()).toBeGreaterThan(0);
            expect(screen.queryByText("Belum ada versi")).toBeNull();
        });

        it("shows the table skeleton while the Riwayat tab loads", () => {
            hooks.history = { ...hooks.history, data: undefined, isLoading: true };
            renderDetail(READER, { section: "history" });

            expect(skeletons()).toBeGreaterThan(0);
            expect(screen.queryByText("Belum ada riwayat perubahan")).toBeNull();
        });

        it("shows the empty state of the Riwayat tab", () => {
            hooks.history = { ...hooks.history, data: pageOf([]) };
            renderDetail(READER, { section: "history" });

            expect(screen.getByText("Belum ada riwayat perubahan")).toBeTruthy();
        });

        it("shows the error state of the Riwayat tab with Coba Lagi", () => {
            hooks.history = { ...hooks.history, data: undefined, isError: true };
            renderDetail(READER, { section: "history" });

            expect(screen.getByText("Riwayat gagal dimuat.")).toBeTruthy();
            fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
            expect(hooks.history.refetch).toHaveBeenCalled();
        });
    });
});
