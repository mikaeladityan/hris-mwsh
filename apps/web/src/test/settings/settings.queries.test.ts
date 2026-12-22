import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/parameter/parameter.service", () => ({
    list: vi.fn(), detail: vi.fn(), listVersions: vi.fn(), listHistory: vi.fn(), impact: vi.fn(),
}));
vi.mock("@/features/settings/approval/approval.service", () => ({ list: vi.fn(), detail: vi.fn() }));
vi.mock("@/features/settings/workflow/workflow.service", () => ({ list: vi.fn(), detail: vi.fn(), listVersions: vi.fn(), versionDetail: vi.fn() }));
vi.mock("@/features/settings/template/template.service", () => ({ list: vi.fn(), detail: vi.fn(), listVersions: vi.fn() }));
vi.mock("@/features/settings/master-data/master-data.service", () => ({ listCompanies: vi.fn(), listLocations: vi.fn(), listItems: vi.fn() }));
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
import { parameterQueries } from "@/features/settings/parameter/parameter.queries";
import { approvalQueries } from "@/features/settings/approval/approval.queries";
import { workflowQueries } from "@/features/settings/workflow/workflow.queries";
import { templateQueries } from "@/features/settings/template/template.queries";
import { masterDataQueries } from "@/features/settings/master-data/master-data.queries";
import { lookupQueries } from "@/features/settings/lookup/lookup.queries";
import { scopeTargetQueries } from "@/features/settings/scope-target/scope-target.queries";
import { MAX_LIST_WINDOW } from "@hris/shared/lib/boundary";

afterEach(() => vi.resetAllMocks());

type Page = { page: number; take: number; total: number };
type ListOptions = {
    queryKey: readonly unknown[];
    staleTime?: unknown;
    initialPageParam: number;
    maxPages?: number;
    queryFn: (ctx: never) => Promise<unknown>;
    getNextPageParam: (last: Page) => number | undefined;
};
const asList = (options: unknown): ListOptions => options as ListOptions;
const fetchFirstPage = (options: ListOptions) => options.queryFn({ pageParam: 1 } as never);

const U = "user-1";
const KEY = "test.max_items";
const ID = "11111111-1111-4111-8111-111111111111";

type Case = { name: string; root: readonly string[]; options: ListOptions; service: () => ReturnType<typeof vi.fn>; take: number; expected: unknown[] };
const cases: Case[] = [
    { name: "parameter list", root: SETTINGS_KEYS.parameter, options: asList(parameterQueries.list(U, { search: "x" })), service: () => vi.mocked(parameterService.list), take: 50, expected: [{ search: "x", page: 1, take: 50 }] },
    { name: "parameter versions", root: SETTINGS_KEYS.parameter, options: asList(parameterQueries.versions(U, KEY, { status: "scheduled" })), service: () => vi.mocked(parameterService.listVersions), take: 50, expected: [KEY, { status: "scheduled", page: 1, take: 50 }] },
    { name: "parameter history", root: SETTINGS_KEYS.parameter, options: asList(parameterQueries.history(U, { target_key: KEY })), service: () => vi.mocked(parameterService.listHistory), take: 50, expected: [{ target_key: KEY, page: 1, take: 50 }] },
    { name: "approval list", root: SETTINGS_KEYS.approval, options: asList(approvalQueries.list(U, { status: "pending" })), service: () => vi.mocked(approvalService.list), take: 50, expected: [{ status: "pending", page: 1, take: 50 }] },
    { name: "workflow list", root: SETTINGS_KEYS.workflow, options: asList(workflowQueries.list(U, {})), service: () => vi.mocked(workflowService.list), take: 50, expected: [{ page: 1, take: 50 }] },
    { name: "workflow versions", root: SETTINGS_KEYS.workflow, options: asList(workflowQueries.versions(U, "test.flow", {})), service: () => vi.mocked(workflowService.listVersions), take: 50, expected: ["test.flow", { page: 1, take: 50 }] },
    { name: "template list", root: SETTINGS_KEYS.template, options: asList(templateQueries.list(U, { kind: "notification" })), service: () => vi.mocked(templateService.list), take: 50, expected: [{ kind: "notification", page: 1, take: 50 }] },
    { name: "template versions", root: SETTINGS_KEYS.template, options: asList(templateQueries.versions(U, "test.tpl")), service: () => vi.mocked(templateService.listVersions), take: 50, expected: ["test.tpl", { page: 1, take: 50 }] },
    { name: "master data companies", root: SETTINGS_KEYS.masterData, options: asList(masterDataQueries.companies(U, { active: true })), service: () => vi.mocked(masterDataService.listCompanies), take: 50, expected: [{ active: true, page: 1, take: 50 }] },
    { name: "master data locations", root: SETTINGS_KEYS.masterData, options: asList(masterDataQueries.locations(U, { company_id: ID })), service: () => vi.mocked(masterDataService.listLocations), take: 50, expected: [{ company_id: ID, page: 1, take: 50 }] },
    { name: "master data items", root: SETTINGS_KEYS.masterData, options: asList(masterDataQueries.items(U, "employee_type", {})), service: () => vi.mocked(masterDataService.listItems), take: 50, expected: ["employee_type", { page: 1, take: 50 }] },
    { name: "lookup companies", root: SETTINGS_KEYS.lookup, options: asList(lookupQueries.companies(U, { search: "a" })), service: () => vi.mocked(lookupService.companies), take: 20, expected: [{ search: "a", page: 1, take: 20 }] },
    { name: "lookup locations", root: SETTINGS_KEYS.lookup, options: asList(lookupQueries.locations(U, { company_id: ID })), service: () => vi.mocked(lookupService.locations), take: 20, expected: [{ company_id: ID, page: 1, take: 20 }] },
    { name: "lookup reference items", root: SETTINGS_KEYS.lookup, options: asList(lookupQueries.referenceItems(U, "employee_type", {})), service: () => vi.mocked(lookupService.referenceItems), take: 20, expected: ["employee_type", { page: 1, take: 20 }] },
    { name: "scope targets", root: SETTINGS_KEYS.scopeTarget, options: asList(scopeTargetQueries.list(U, { level: "division", search: "p" })), service: () => vi.mocked(scopeTargetService.list), take: 20, expected: [{ level: "division", search: "p", page: 1, take: 20 }] },
];

describe.each(cases)("$name query", ({ root, options, service, take, expected }) => {
    it("nests its key under the feature root", () => {
        expect(options.queryKey.slice(0, root.length)).toEqual([...root]);
    });

    it("is infinite from page 1 with the screen page size and a 30 s staleTime", async () => {
        service().mockResolvedValue({ items: [], total: 0, page: 1, take });
        expect(options.initialPageParam).toBe(1);
        expect(options.staleTime).toBe(30_000);
        await fetchFirstPage(options);
        expect(service().mock.calls).toEqual([expected]);
        expect(take === 50 || take === 20).toBe(true);
    });

    it("keeps the default maxPages and pages with nextListPage", () => {
        expect(options.maxPages).toBeUndefined();
        expect(options.getNextPageParam({ page: 1, take, total: take * 2 })).toBe(2);
        expect(options.getNextPageParam({ page: 2, take, total: take * 2 })).toBeUndefined();
        expect(options.getNextPageParam({ page: MAX_LIST_WINDOW / take, take, total: MAX_LIST_WINDOW * 2 })).toBeUndefined();
    });
});

describe("filters split the keys", () => {
    it("two filter sets give two list keys", () => {
        expect(parameterQueries.list(U, { search: "a" }).queryKey).not.toEqual(parameterQueries.list(U, { search: "b" }).queryKey);
        expect(approvalQueries.list(U, { status: "pending" }).queryKey).not.toEqual(approvalQueries.list(U, { status: "decided" }).queryKey);
    });
});

describe("approval count", () => {
    it("polls every 60 s and reads the total of a one-row page", async () => {
        const options = approvalQueries.count(U, { status: "pending", assigned_to_me: true });
        expect(options.refetchInterval).toBe(60_000);
        expect(options.queryKey.slice(0, 1)).toEqual([...SETTINGS_KEYS.approval]);
        vi.mocked(approvalService.list).mockResolvedValueOnce({ items: [], total: 7, page: 1, take: 1, query: {} });
        const result = await (options.queryFn as (ctx: never) => Promise<unknown>)({} as never);
        expect(vi.mocked(approvalService.list).mock.calls).toEqual([[{ status: "pending", assigned_to_me: true, page: 1, take: 1 }]]);
        expect(result).toBe(7);
    });
});

describe("detail queries", () => {
    it("parameter detail and impact nest under the parameter root", () => {
        expect(parameterQueries.detail(U, KEY).queryKey.slice(0, 1)).toEqual([...SETTINGS_KEYS.parameter]);
        expect(parameterQueries.impact(U, KEY, { scope_level: "global", effective_from: "2027-01-01" }).queryKey.slice(0, 1)).toEqual([...SETTINGS_KEYS.parameter]);
    });

    it("approval, workflow and template detail call their services with the id or key", async () => {
        vi.mocked(approvalService.detail).mockResolvedValueOnce({} as never);
        vi.mocked(workflowService.detail).mockResolvedValueOnce({} as never);
        vi.mocked(templateService.detail).mockResolvedValueOnce({} as never);
        await (approvalQueries.detail(U, ID).queryFn as (ctx: never) => Promise<unknown>)({} as never);
        await (workflowQueries.detail(U, "test.flow").queryFn as (ctx: never) => Promise<unknown>)({} as never);
        await (templateQueries.detail(U, "test.tpl").queryFn as (ctx: never) => Promise<unknown>)({} as never);
        expect(vi.mocked(approvalService.detail).mock.calls).toEqual([[ID]]);
        expect(vi.mocked(workflowService.detail).mock.calls).toEqual([["test.flow"]]);
        expect(vi.mocked(templateService.detail).mock.calls).toEqual([["test.tpl"]]);
    });
});
