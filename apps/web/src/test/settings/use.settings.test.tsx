/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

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
import * as workflowService from "@/features/settings/workflow/workflow.service";
import * as templateService from "@/features/settings/template/template.service";
import * as masterDataService from "@/features/settings/master-data/master-data.service";
import * as lookupService from "@/features/settings/lookup/lookup.service";
import * as scopeTargetService from "@/features/settings/scope-target/scope-target.service";
import {
    isSettingsChange,
    useActionParameterVersion,
    useFormParameterVersion,
    useParameterImpact,
    useParameterList,
} from "@/features/settings/parameter/use.parameter";
import { useActionApproval, useApprovalCount } from "@/features/settings/approval/use.approval";
import { useFormWorkflowVersion } from "@/features/settings/workflow/use.workflow";
import { useFormTemplateVersion } from "@/features/settings/template/use.template";
import { useActionMasterData, useFormMasterData } from "@/features/settings/master-data/use.master-data";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { useScopeTargets } from "@/features/settings/scope-target/use.scope-target";
import { RBAC_KEYS } from "@/features/rbac/rbac-keys";

function makeWrapper() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>;
    return { qc, wrapper };
}
afterEach(() => vi.resetAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const keyOf = (mock: ReturnType<typeof vi.fn>, call: number, arg: number): string =>
    (mock.mock.calls[call]?.[arg] as { idempotency_key: string }).idempotency_key;

// Every write hook with an idempotency_key: one key per dialog open (FS10).
const wrappers = new Map<string, ReturnType<typeof makeWrapper>>();
const renderWrite = <TVars,>(name: string, useHook: () => { mutation: { mutateAsync: (vars: TVars) => Promise<unknown> }; resetKey: () => void }, vars: (v: "a" | "b") => TVars) => {
    const ctx = makeWrapper();
    wrappers.set(name, ctx);
    const { result } = renderHook(useHook, { wrapper: ctx.wrapper });
    return { send: (v: "a" | "b") => result.current.mutation.mutateAsync(vars(v)), resetKey: () => result.current.resetKey() };
};

const body = (v: "a" | "b") => ({ reason: v === "a" ? "Reason A" : "Reason B" });
const versionBody = (v: "a" | "b") => ({ scope_level: "global" as const, scope_id: null, value: v === "a" ? 1 : 2, effective_from: "2027-01-01", reason: "Review" });
const workflowBody = (v: "a" | "b") => ({ company_id: null, effective_from: "2027-01-01", reason: v, steps: [] });
const templateBody = (v: "a" | "b") => ({ title: v, body: "Isi", effective_from: "2027-01-01", reason: "Wording" });
const companyBody = (v: "a" | "b") => ({ code: v === "a" ? "C1" : "C2", legal_name: "Company" });
const locationBody = (v: "a" | "b") => ({ company_id: ID, code: v, name: "Site", location_type_id: ID, time_zone: "Asia/Jakarta" });
const itemBody = (v: "a" | "b") => ({ code: v, name: "Item", sort_order: 1 });

const cases: {
    name: string;
    service: () => ReturnType<typeof vi.fn>;
    bodyArg: number;
    roots: readonly (readonly string[])[];
    make: (name: string) => { send: (v: "a" | "b") => Promise<unknown>; resetKey: () => void };
}[] = [
    { name: "parameter create", service: () => vi.mocked(parameterService.createVersion), bodyArg: 1, roots: [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval], make: (n) => renderWrite(n, () => { const h = useFormParameterVersion(); return { mutation: h.create, resetKey: h.resetKey }; }, (v) => ({ key: "test.max_items", body: versionBody(v) })) },
    { name: "parameter update", service: () => vi.mocked(parameterService.updateVersion), bodyArg: 2, roots: [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval], make: (n) => renderWrite(n, () => { const h = useFormParameterVersion(); return { mutation: h.update, resetKey: h.resetKey }; }, (v) => ({ key: "test.max_items", versionId: ID, body: versionBody(v) })) },
    { name: "parameter cancel", service: () => vi.mocked(parameterService.cancelVersion), bodyArg: 2, roots: [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval], make: (n) => renderWrite(n, () => { const h = useActionParameterVersion(); return { mutation: h.cancel, resetKey: h.resetKey }; }, (v) => ({ key: "test.max_items", versionId: ID, body: body(v) })) },
    { name: "approval approve", service: () => vi.mocked(approvalService.approve), bodyArg: 1, roots: [SETTINGS_KEYS.approval, SETTINGS_KEYS.parameter, SETTINGS_KEYS.workflow, SETTINGS_KEYS.template], make: (n) => renderWrite(n, () => { const h = useActionApproval(); return { mutation: h.approve, resetKey: h.resetKey }; }, (v) => ({ changeId: ID, body: { password: `pw-${v}` } })) },
    { name: "approval reject", service: () => vi.mocked(approvalService.reject), bodyArg: 1, roots: [SETTINGS_KEYS.approval], make: (n) => renderWrite(n, () => { const h = useActionApproval(); return { mutation: h.reject, resetKey: h.resetKey }; }, (v) => ({ changeId: ID, body: { note: v } })) },
    { name: "workflow create", service: () => vi.mocked(workflowService.createVersion), bodyArg: 1, roots: [SETTINGS_KEYS.workflow, SETTINGS_KEYS.approval], make: (n) => renderWrite(n, () => { const h = useFormWorkflowVersion(); return { mutation: h.create, resetKey: h.resetKey }; }, (v) => ({ key: "test.flow", body: workflowBody(v) })) },
    { name: "template create", service: () => vi.mocked(templateService.createVersion), bodyArg: 1, roots: [SETTINGS_KEYS.template, SETTINGS_KEYS.approval], make: (n) => renderWrite(n, () => { const h = useFormTemplateVersion(); return { mutation: h.create, resetKey: h.resetKey }; }, (v) => ({ key: "test.tpl", body: templateBody(v) })) },
    { name: "company create", service: () => vi.mocked(masterDataService.createCompany), bodyArg: 0, roots: [SETTINGS_KEYS.masterData, SETTINGS_KEYS.lookup, SETTINGS_KEYS.scopeTarget, RBAC_KEYS.account], make: (n) => renderWrite(n, () => { const h = useFormMasterData(); return { mutation: h.createCompany, resetKey: h.resetKey }; }, companyBody) },
    { name: "location create", service: () => vi.mocked(masterDataService.createLocation), bodyArg: 0, roots: [SETTINGS_KEYS.masterData, SETTINGS_KEYS.lookup, SETTINGS_KEYS.scopeTarget, RBAC_KEYS.account], make: (n) => renderWrite(n, () => { const h = useFormMasterData(); return { mutation: h.createLocation, resetKey: h.resetKey }; }, locationBody) },
    { name: "reference item create", service: () => vi.mocked(masterDataService.createItem), bodyArg: 1, roots: [SETTINGS_KEYS.masterData, SETTINGS_KEYS.lookup, SETTINGS_KEYS.scopeTarget, RBAC_KEYS.account], make: (n) => renderWrite(n, () => { const h = useFormMasterData(); return { mutation: h.createItem, resetKey: h.resetKey }; }, (v) => ({ kind: "employee_type", body: itemBody(v) })) },
];

describe.each(cases)("$name idempotency_key and invalidation", ({ name, service, bodyArg, roots, make }) => {
    it("sends a UUID key and invalidates its roots with type all", async () => {
        service().mockResolvedValue({});
        const hook = make(name);
        await act(async () => { await hook.send("a"); });
        expect(keyOf(service(), 0, bodyArg)).toMatch(UUID);
        const qc = wrappers.get(name)!.qc;
        for (const root of roots) expect(qc.invalidateQueries).toHaveBeenCalledWith({ queryKey: root, type: "all" });
    });

    it("reuses the key for the same payload after a failed attempt", async () => {
        service().mockRejectedValueOnce(new Error("lost answer")).mockResolvedValueOnce({});
        const hook = make(name);
        await act(async () => { await hook.send("a").catch(() => undefined); });
        await act(async () => { await hook.send("a"); });
        expect(keyOf(service(), 1, bodyArg)).toBe(keyOf(service(), 0, bodyArg));
    });

    it("sends a new key for a changed payload, after success, and after resetKey", async () => {
        service().mockResolvedValue({});
        const hook = make(name);
        await act(async () => { await hook.send("a"); });
        await act(async () => { await hook.send("a"); });
        expect(keyOf(service(), 1, bodyArg)).not.toBe(keyOf(service(), 0, bodyArg));
        await act(async () => { await hook.send("b"); });
        expect(keyOf(service(), 2, bodyArg)).not.toBe(keyOf(service(), 1, bodyArg));
        service().mockRejectedValueOnce(new Error("lost answer"));
        await act(async () => { await hook.send("b").catch(() => undefined); });
        act(() => hook.resetKey());
        await act(async () => { await hook.send("b"); });
        expect(keyOf(service(), 4, bodyArg)).not.toBe(keyOf(service(), 3, bodyArg));
    });

    it("releases the key on 409 IDEMPOTENCY_KEY_REUSED", async () => {
        service()
            .mockRejectedValueOnce(new ApiClientError(409, "Key reused", { success: false, code: "IDEMPOTENCY_KEY_REUSED", message: "x" }))
            .mockResolvedValueOnce({});
        const hook = make(name);
        await act(async () => { await hook.send("a").catch(() => undefined); });
        await act(async () => { await hook.send("a"); });
        expect(keyOf(service(), 1, bodyArg)).not.toBe(keyOf(service(), 0, bodyArg));
    });
});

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
