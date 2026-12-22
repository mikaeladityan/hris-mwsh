import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/parameter/parameter.service", () => ({}));
vi.mock("@/features/settings/approval/approval.service", () => ({}));
vi.mock("@/features/settings/workflow/workflow.service", () => ({}));
vi.mock("@/features/settings/template/template.service", () => ({}));
vi.mock("@/features/settings/master-data/master-data.service", () => ({}));
vi.mock("@/features/settings/lookup/lookup.service", () => ({}));
vi.mock("@/features/settings/scope-target/scope-target.service", () => ({}));

import { approvalQueries } from "@/features/settings/approval/approval.queries";
import { lookupQueries } from "@/features/settings/lookup/lookup.queries";
import { masterDataQueries } from "@/features/settings/master-data/master-data.queries";
import { parameterQueries } from "@/features/settings/parameter/parameter.queries";
import { scopeTargetQueries } from "@/features/settings/scope-target/scope-target.queries";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { templateQueries } from "@/features/settings/template/template.queries";
import { workflowQueries } from "@/features/settings/workflow/workflow.queries";

// FS-1 (security review F1): the key carries the signed-in account id as its second part, as `rbacAccountQueries` does.
const A = "account-a";
const B = "account-b";
const KEY = "test.max_items";
const ID = "11111111-1111-4111-8111-111111111111";

const factories: { name: string; root: readonly string[]; make: (scope: string) => { queryKey: readonly unknown[] } }[] = [
    { name: "parameter list", root: SETTINGS_KEYS.parameter, make: (s) => parameterQueries.list(s, {}) },
    { name: "parameter detail", root: SETTINGS_KEYS.parameter, make: (s) => parameterQueries.detail(s, KEY) },
    { name: "parameter versions", root: SETTINGS_KEYS.parameter, make: (s) => parameterQueries.versions(s, KEY, {}) },
    { name: "parameter history", root: SETTINGS_KEYS.parameter, make: (s) => parameterQueries.history(s, {}) },
    { name: "parameter impact", root: SETTINGS_KEYS.parameter, make: (s) => parameterQueries.impact(s, KEY, { scope_level: "global", effective_from: "2027-01-01" }) },
    { name: "approval list", root: SETTINGS_KEYS.approval, make: (s) => approvalQueries.list(s, {}) },
    { name: "approval detail", root: SETTINGS_KEYS.approval, make: (s) => approvalQueries.detail(s, ID) },
    { name: "approval count", root: SETTINGS_KEYS.approval, make: (s) => approvalQueries.count(s, { status: "pending" }) },
    { name: "workflow list", root: SETTINGS_KEYS.workflow, make: (s) => workflowQueries.list(s, {}) },
    { name: "workflow detail", root: SETTINGS_KEYS.workflow, make: (s) => workflowQueries.detail(s, "test.flow") },
    { name: "workflow versions", root: SETTINGS_KEYS.workflow, make: (s) => workflowQueries.versions(s, "test.flow", {}) },
    { name: "workflow version detail", root: SETTINGS_KEYS.workflow, make: (s) => workflowQueries.versionDetail(s, "test.flow", ID) },
    { name: "template list", root: SETTINGS_KEYS.template, make: (s) => templateQueries.list(s, {}) },
    { name: "template detail", root: SETTINGS_KEYS.template, make: (s) => templateQueries.detail(s, "test.tpl") },
    { name: "template versions", root: SETTINGS_KEYS.template, make: (s) => templateQueries.versions(s, "test.tpl") },
    { name: "master data companies", root: SETTINGS_KEYS.masterData, make: (s) => masterDataQueries.companies(s, {}) },
    { name: "master data locations", root: SETTINGS_KEYS.masterData, make: (s) => masterDataQueries.locations(s, {}) },
    { name: "master data items", root: SETTINGS_KEYS.masterData, make: (s) => masterDataQueries.items(s, "employee_type", {}) },
    { name: "lookup companies", root: SETTINGS_KEYS.lookup, make: (s) => lookupQueries.companies(s, {}) },
    { name: "lookup locations", root: SETTINGS_KEYS.lookup, make: (s) => lookupQueries.locations(s, {}) },
    { name: "lookup reference items", root: SETTINGS_KEYS.lookup, make: (s) => lookupQueries.referenceItems(s, "employee_type", {}) },
    { name: "scope targets", root: SETTINGS_KEYS.scopeTarget, make: (s) => scopeTargetQueries.list(s, { level: "division" }) },
];

describe.each(factories)("$name key", ({ root, make }) => {
    it("keeps the root first and the account id second", () => {
        expect(make(A).queryKey.slice(0, root.length + 1)).toEqual([...root, A]);
    });

    it("differs between two accounts", () => {
        expect(make(A).queryKey).not.toEqual(make(B).queryKey);
    });

    it("is still matched by an invalidation of its root", () => {
        const qc = new QueryClient();
        qc.setQueryData(make(A).queryKey, "a");
        expect(qc.getQueryCache().findAll({ queryKey: root as readonly unknown[] })).toHaveLength(1);
    });
});

describe("a cached entry of one account", () => {
    it("is not returned for another account", () => {
        const qc = new QueryClient();
        const cached = { key: KEY, name: "of account A" };
        qc.setQueryData(["settings.parameter", A, "detail", KEY], cached);
        expect(qc.getQueryData(parameterQueries.detail(B, KEY).queryKey)).toBeUndefined();
        expect(qc.getQueryData(parameterQueries.detail(A, KEY).queryKey)).toEqual(cached);
    });
});
