/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/parameter/parameter.service", () => ({
    list: vi.fn(), detail: vi.fn(), listVersions: vi.fn(), listHistory: vi.fn(), impact: vi.fn(),
    createVersion: vi.fn(), updateVersion: vi.fn(), cancelVersion: vi.fn(),
}));
vi.mock("@/features/settings/approval/approval.service", () => ({ list: vi.fn(), detail: vi.fn(), approve: vi.fn(), reject: vi.fn() }));
vi.mock("@/features/settings/workflow/workflow.service", () => ({ list: vi.fn(), detail: vi.fn(), listVersions: vi.fn(), versionDetail: vi.fn(), createVersion: vi.fn() }));
vi.mock("@/features/settings/template/template.service", () => ({ list: vi.fn(), detail: vi.fn(), listVersions: vi.fn(), createVersion: vi.fn() }));
vi.mock("@/features/settings/master-data/master-data.service", () => ({
    listCompanies: vi.fn(), createCompany: vi.fn(), updateCompany: vi.fn(), removeCompany: vi.fn(),
    listLocations: vi.fn(), createLocation: vi.fn(), updateLocation: vi.fn(), removeLocation: vi.fn(),
    listItems: vi.fn(), createItem: vi.fn(), updateItem: vi.fn(), removeItem: vi.fn(),
}));
vi.mock("@/features/settings/lookup/lookup.service", () => ({ companies: vi.fn(), locations: vi.fn(), referenceItems: vi.fn() }));
vi.mock("@/features/settings/scope-target/scope-target.service", () => ({ list: vi.fn() }));

import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import * as parameterService from "@/features/settings/parameter/parameter.service";
import * as approvalService from "@/features/settings/approval/approval.service";
import * as masterDataService from "@/features/settings/master-data/master-data.service";
import * as lookupService from "@/features/settings/lookup/lookup.service";
import * as scopeTargetService from "@/features/settings/scope-target/scope-target.service";
import { isSettingsChange, useParameterImpact, useParameterList } from "@/features/settings/parameter/use.parameter";
import { useApprovalCount } from "@/features/settings/approval/use.approval";
import { useActionMasterData } from "@/features/settings/master-data/use.master-data";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { useScopeTargets } from "@/features/settings/scope-target/use.scope-target";

function makeWrapper() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
    return { qc, wrapper };
}
afterEach(() => vi.resetAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
describe("isSettingsChange", () => {
    it("tells a pending change (202) from a version (201)", () => {
        expect(isSettingsChange({ id: ID, target_type: "parameter", action: "create" } as never)).toBe(true);
        expect(isSettingsChange({ id: ID, parameter_key: "test.max_items" } as never)).toBe(false);
    });
});

describe("master data delete actions", () => {
    it("removeCompany calls the service and invalidates the master data roots", async () => {
        vi.mocked(masterDataService.removeCompany).mockResolvedValueOnce(undefined);
        const { qc, wrapper } = makeWrapper();
        const { result } = renderHook(() => useActionMasterData(), { wrapper });
        await act(async () => { await result.current.removeCompany.mutateAsync(ID); });
        expect(vi.mocked(masterDataService.removeCompany).mock.calls).toEqual([[ID]]);
        expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: SETTINGS_KEYS.masterData, type: "all" });
    });

    it("removeItem sends the kind and the id", async () => {
        vi.mocked(masterDataService.removeItem).mockResolvedValueOnce(undefined);
        const { wrapper } = makeWrapper();
        const { result } = renderHook(() => useActionMasterData(), { wrapper });
        await act(async () => { await result.current.removeItem.mutateAsync({ kind: "employee_type", id: ID }); });
        expect(vi.mocked(masterDataService.removeItem).mock.calls).toEqual([["employee_type", ID]]);
    });
});

describe("READ hooks", () => {
    it("useParameterList does not fetch when disabled and loads page 1 with take 50 when enabled", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(parameterService.list).mockResolvedValue({ items: [], total: 0, page: 1, take: 50, query: {} });
        renderHook(() => useParameterList({}, false), { wrapper });
        expect(parameterService.list).not.toHaveBeenCalled();
        const { result } = renderHook(() => useParameterList({ search: "x" }, true), { wrapper });
        await waitFor(() => expect(result.current.data?.pages).toHaveLength(1));
        expect(vi.mocked(parameterService.list).mock.calls).toEqual([[{ search: "x", page: 1, take: 50 }]]);
    });

    it("useParameterImpact stays idle until a query is given", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(parameterService.impact).mockResolvedValue({ account_count: 2, affected_versions: [] });
        renderHook(() => useParameterImpact("test.max_items", null), { wrapper });
        expect(parameterService.impact).not.toHaveBeenCalled();
        const query = { scope_level: "global" as const, effective_from: "2027-01-01" };
        const { result } = renderHook(() => useParameterImpact("test.max_items", query), { wrapper });
        await waitFor(() => expect(result.current.data?.account_count).toBe(2));
        expect(vi.mocked(parameterService.impact).mock.calls).toEqual([["test.max_items", query]]);
    });

    it("useApprovalCount returns the total of a one-row page", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(approvalService.list).mockResolvedValue({ items: [], total: 4, page: 1, take: 1, query: {} });
        const { result } = renderHook(() => useApprovalCount({ status: "pending", assigned_to_me: true }, true), { wrapper });
        await waitFor(() => expect(result.current.data).toBe(4));
        expect(vi.mocked(approvalService.list).mock.calls).toEqual([[{ status: "pending", assigned_to_me: true, page: 1, take: 1 }]]);
    });

    it("useLookupCompanies and useScopeTargets load 20 rows per page", async () => {
        const { wrapper } = makeWrapper();
        vi.mocked(lookupService.companies).mockResolvedValue({ items: [], total: 0, page: 1, take: 20, query: {} });
        vi.mocked(scopeTargetService.list).mockResolvedValue({ items: [], total: 0, page: 1, take: 20, query: {} });
        const lookup = renderHook(() => useLookupCompanies({ search: "a" }), { wrapper });
        const targets = renderHook(() => useScopeTargets({ level: "position" }, true), { wrapper });
        await waitFor(() => expect(lookup.result.current.data?.pages).toHaveLength(1));
        await waitFor(() => expect(targets.result.current.data?.pages).toHaveLength(1));
        expect(vi.mocked(lookupService.companies).mock.calls).toEqual([[{ search: "a", page: 1, take: 20 }]]);
        expect(vi.mocked(scopeTargetService.list).mock.calls).toEqual([[{ level: "position", page: 1, take: 20 }]]);
    });
});
