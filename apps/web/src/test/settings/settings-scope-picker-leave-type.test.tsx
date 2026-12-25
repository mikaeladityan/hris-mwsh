/** @vitest-environment jsdom */
// T119: the Settings scope level "Jenis Cuti/Izin" (settings delta-time-off §2). The level select of the version form, the
// level filter of the version table, and the target search of the level. A parameter that does not list the level does
// not show it. Real components; fakes only for the target search hook and the versions read.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { useForm } from "react-hook-form";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import type { ResponseSettingsParameterDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const LEAVE_TYPE_ID = "7a3c1d52-9b6e-4f08-a1d4-3e5b7c9d1f20";

const hooks = vi.hoisted(() => ({
    versions: { data: undefined as unknown, isLoading: false, isError: false, hasNextPage: false, fetchNextPage: vi.fn() },
    scopeTargets: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: ({ children, to }: { children: React.ReactNode; to: string }) => <a href={to}>{children}</a>,
}));
vi.mock("@/features/settings/parameter/use.parameter", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/features/settings/parameter/use.parameter")>()),
    useParameterVersions: () => hooks.versions,
}));
vi.mock("@/features/settings/scope-target/use.scope-target", () => ({
    useScopeTargets: (params: unknown, enabled: boolean) => {
        hooks.scopeTargets(params, enabled);
        return {
            data: { pages: [{ items: [{ id: LEAVE_TYPE_ID, name: "Cuti Tahunan", company_name: null }], page: 1, take: 20, total: 1 }] },
            isLoading: false,
            isError: false,
            hasNextPage: false,
            fetchNextPage: vi.fn(),
            refetch: vi.fn(),
        };
    },
}));

import { allowedScopeLevels } from "@/features/settings/parameter/parameter-value";
import { useCancelVersionSlot } from "@/features/settings/parameter/use.parameter";
import { VersionScopeFields } from "@/features/settings/parameter/components/version-scope-fields";
import { VersionTable } from "@/features/settings/parameter/components/version-table";
import type { VersionFormValues } from "@/features/settings/parameter/version-form.schema";

globalThis.ResizeObserver ??= class {
    observe() {}
    unobserve() {}
    disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;
// jsdom has no pointer capture; the Radix select reads it.
Element.prototype.hasPointerCapture ??= () => false;

const maker = (permissions: string[]): AuthUser => ({
    id: "me",
    email: "me@example.test",
    status: "ACTIVE",
    role: "maker",
    permissions,
    profile: { first_name: "Me", last_name: null, photo: null },
});
function renderWith(ui: React.ReactNode) {
    const store = createStore();
    store.set(currentUserAtom, maker([PERMISSIONS.settings.read]));
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <JotaiProvider store={store}>{ui}</JotaiProvider>
        </QueryClientProvider>,
    );
}

beforeEach(() => {
    hooks.versions = { data: { pages: [{ items: [], page: 1, take: 50, total: 0 }] }, isLoading: false, isError: false, hasNextPage: false, fetchNextPage: vi.fn() };
});
afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe("SettingsScopePickerLeaveType", () => {
    function Fields({ level, levels }: { level: VersionFormValues["scope_level"]; levels: VersionFormValues["scope_level"][] }) {
        const form = useForm<VersionFormValues>({ defaultValues: { scope_level: level, scope_id: "" } });
        return <VersionScopeFields control={form.control} errors={form.formState.errors} levels={levels} level={level} onLevelChange={() => undefined} />;
    }

    it("offers `Jenis Cuti/Izin` in the level select when the parameter allows the level", () => {
        renderWith(<Fields level="global" levels={["global", "company", "employee_type", "leave_type", "employee"]} />);
        fireEvent.click(screen.getByRole("combobox", { name: /Level/ }));
        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["Global", "Perusahaan", "Tipe Karyawan", "Jenis Cuti/Izin", "Karyawan"]);
    });

    it("does not offer the level for a parameter that does not list it", () => {
        renderWith(<Fields level="global" levels={["global", "company", "employee_type"]} />);
        fireEvent.click(screen.getByRole("combobox", { name: /Level/ }));
        expect(screen.queryByRole("option", { name: "Jenis Cuti/Izin" })).toBeNull();
    });

    it("searches the targets of the level leave_type, and lists the leave types by name", () => {
        renderWith(<Fields level="leave_type" levels={["global", "leave_type"]} />);
        expect(hooks.scopeTargets).toHaveBeenLastCalledWith({ level: "leave_type" }, true);
        fireEvent.click(screen.getByRole("combobox", { name: /Target/ }));
        expect(screen.getByText("Cuti Tahunan")).toBeTruthy();
    });

    it("writes the level only for an actor with `company:access:all`: a leave type belongs to no single company", () => {
        const levels = ["global", "company", "leave_type"] as const;
        expect(allowedScopeLevels(levels, true)).toEqual(["global", "company", "leave_type"]);
        expect(allowedScopeLevels(levels, false)).toEqual(["company"]);
    });

    it("lists the level in the filter of the version table and shows the Target filter for it", () => {
        // reason: a detail DTO with only the fields that the table reads.
        const detail = { key: "leave.annual.quota", unit: null, scope_levels: ["global", "leave_type"] } as unknown as ResponseSettingsParameterDetailDTO;
        const onSearchChange = vi.fn();
        function Table({ level }: { level?: "leave_type" }) {
            const slot = useCancelVersionSlot();
            return <VersionTable detail={detail} search={{ ...(level ? { scope_level: level } : {}), take: 50 } as never} onSearchChange={onSearchChange} cancelSlot={slot} />;
        }
        const { unmount } = renderWith(<Table />);
        fireEvent.click(screen.getByRole("combobox", { name: "Level" }));
        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["Semua Level", "Global", "Jenis Cuti/Izin"]);
        // Choosing the level updates the filter of the URL (tofe-r1-s62-F1); the URL then gives the search back as `level`.
        fireEvent.click(screen.getByRole("option", { name: "Jenis Cuti/Izin" }));
        expect(onSearchChange).toHaveBeenCalledWith(expect.objectContaining({ scope_level: "leave_type" }));
        unmount();
        renderWith(<Table level="leave_type" />);
        expect(screen.getByRole("combobox", { name: "Target" })).toBeTruthy();
        fireEvent.click(screen.getByRole("combobox", { name: "Target" }));
        expect(hooks.scopeTargets).toHaveBeenLastCalledWith({ level: "leave_type" }, true);
    });
});
