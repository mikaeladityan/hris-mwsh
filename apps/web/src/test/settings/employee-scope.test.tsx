/** @vitest-environment jsdom */
// T47: the Settings level "Karyawan" is no longer hidden (settings/README.md → Delta; E-AC29, E-AC30). The level select,
// the level filter, the target search, and the impact section. The master data lists have their own rows in
// `master-data-list.test.tsx`. Real components; fakes only for the reads and the target search hook.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { useForm } from "react-hook-form";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import type { ResponseSettingsImpactDTO, ResponseSettingsParameterDetailDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const EMPLOYEE_ID = "5f1d6a8e-1a2b-4c3d-8e4f-5a6b7c8d9e0f";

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
            data: { pages: [{ items: [{ id: EMPLOYEE_ID, name: "Budi Santoso", company_name: "PT Maju" }], page: 1, take: 20, total: 1 }] },
            isLoading: false,
            isError: false,
            hasNextPage: false,
            fetchNextPage: vi.fn(),
            refetch: vi.fn(),
        };
    },
}));

import { ImpactSummary } from "@/features/settings/components/impact-summary";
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

function user(permissions: string[]): AuthUser {
    return { id: "me", email: "me@example.test", status: "ACTIVE", role: "maker", permissions, profile: { first_name: "Me", last_name: null, photo: null } };
}
function renderWith(ui: React.ReactNode, permissions: string[] = [PERMISSIONS.settings.read]) {
    const store = createStore();
    store.set(currentUserAtom, user(permissions));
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

const impact = (patch: Partial<ResponseSettingsImpactDTO>): ResponseSettingsImpactDTO => ({ account_count: null, employee_count: null, affected_versions: [], ...patch });

describe("impact section: employee_count (E-AC30)", () => {
    it("shows the employee count of a company, location, employee type, or employee scope", () => {
        renderWith(<ImpactSummary impact={impact({ employee_count: 3 })} unit={null} />);
        expect(screen.getByText("3 karyawan")).toBeTruthy();
        expect(screen.queryByText(/akun/)).toBeNull();
    });

    it("shows the account count of a division or position scope", () => {
        renderWith(<ImpactSummary impact={impact({ account_count: 4 })} unit={null} />);
        expect(screen.getByText("4 akun")).toBeTruthy();
        expect(screen.queryByText(/karyawan/)).toBeNull();
    });

    it("shows both counts when the API sends both", () => {
        renderWith(<ImpactSummary impact={impact({ account_count: 4, employee_count: 3 })} unit={null} />);
        expect(screen.getByText("4 akun")).toBeTruthy();
        expect(screen.getByText("3 karyawan")).toBeTruthy();
    });

    it("shows zero as a count, not as a missing value", () => {
        renderWith(<ImpactSummary impact={impact({ employee_count: 0 })} unit={null} />);
        expect(screen.getByText("0 karyawan")).toBeTruthy();
    });

    it("shows a note when the scope has no count, and not the old module note", () => {
        renderWith(<ImpactSummary impact={impact({})} unit={null} />);
        expect(screen.getByText("Jumlah tidak tersedia untuk level ini")).toBeTruthy();
        expect(screen.queryByText(/setelah modul Data Karyawan dibuat/)).toBeNull();
    });
});

describe("target search of the level Karyawan (E-AC29)", () => {
    function Fields({ level }: { level: VersionFormValues["scope_level"] }) {
        const form = useForm<VersionFormValues>({ defaultValues: { scope_level: level, scope_id: "" } });
        return (
            <VersionScopeFields control={form.control} errors={form.formState.errors} levels={["global", "company", "employee"]} level={level} onLevelChange={() => undefined} />
        );
    }

    it("searches the targets of the level employee, as the maker with settings:read", () => {
        renderWith(<Fields level="employee" />);
        expect(hooks.scopeTargets).toHaveBeenLastCalledWith({ level: "employee" }, true);
        expect(screen.getByRole("combobox", { name: /Target/ })).toBeTruthy();
    });

    it("offers Karyawan in the level select", () => {
        renderWith(<Fields level="company" />);
        fireEvent.click(screen.getByRole("combobox", { name: /Level/ }));
        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["Global", "Perusahaan", "Karyawan"]);
    });
});

describe("level filter of the version table (E-AC29)", () => {
    // reason: a detail DTO with only the fields that the table reads.
    const detail = { key: "employee.number.format", unit: null, scope_levels: ["global", "company", "employee_type", "employee"] } as unknown as ResponseSettingsParameterDetailDTO;

    function Table({ level }: { level?: "employee" | "company" }) {
        const slot = useCancelVersionSlot();
        return <VersionTable detail={detail} search={{ ...(level ? { scope_level: level } : {}), take: 50 } as never} onSearchChange={vi.fn()} cancelSlot={slot} />;
    }

    it("lists Karyawan among the level options", () => {
        renderWith(<Table />);
        fireEvent.click(screen.getByRole("combobox", { name: "Level" }));
        expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual(["Semua Level", "Global", "Perusahaan", "Tipe Karyawan", "Karyawan"]);
    });

    it("shows the Target filter for the level Karyawan, and asks the targets of that level", () => {
        renderWith(<Table level="employee" />);
        expect(screen.getByRole("combobox", { name: "Target" })).toBeTruthy();
        fireEvent.click(screen.getByRole("combobox", { name: "Target" }));
        expect(hooks.scopeTargets).toHaveBeenLastCalledWith({ level: "employee" }, true);
        expect(screen.getByText("Budi Santoso")).toBeTruthy();
        expect(screen.getByText("PT Maju")).toBeTruthy();
    });
});
