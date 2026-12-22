import { expect, test } from "bun:test";
import {
  QuerySettingsApprovalSearchSchema,
  QuerySettingsMasterDataSearchSchema,
  QuerySettingsParameterDetailSearchSchema,
  QuerySettingsParameterSearchSchema,
  QuerySettingsTemplateSearchSchema,
  QuerySettingsWorkflowSearchSchema,
  toSettingsParameterQuery,
  toSettingsTemplateQuery,
  toSettingsVersionQuery,
  toSettingsWorkflowQuery,
} from "./search.schema.js";

const id = "aaaaaaaa-0000-0000-0000-000000000002";

test("parameters: no key is required, and a URL boolean string is read", () => {
  expect(QuerySettingsParameterSearchSchema.parse({})).toEqual({});
  expect(QuerySettingsParameterSearchSchema.parse({ search: " rate ", owner_module: "leave", sensitive: "true" })).toEqual({
    search: "rate",
    owner_module: "leave",
    sensitive: true,
  });
  expect(QuerySettingsParameterSearchSchema.safeParse({ search: "a".repeat(101) }).success).toBe(false);
  expect(QuerySettingsParameterSearchSchema.safeParse({ sensitive: "maybe" }).success).toBe(false);
});

test("parameter detail: the section defaults to versions and the filters follow the contract enums", () => {
  expect(QuerySettingsParameterDetailSearchSchema.parse({})).toEqual({ section: "versions" });
  expect(QuerySettingsParameterDetailSearchSchema.parse({ section: "history", scope_level: "company", scope_id: id, status: "scheduled" })).toEqual({
    section: "history",
    scope_level: "company",
    scope_id: id,
    status: "scheduled",
  });
  expect(QuerySettingsParameterDetailSearchSchema.safeParse({ section: "other" }).success).toBe(false);
  expect(QuerySettingsParameterDetailSearchSchema.safeParse({ scope_level: "planet" }).success).toBe(false);
  expect(QuerySettingsParameterDetailSearchSchema.safeParse({ scope_id: "not-a-guid" }).success).toBe(false);
  expect(QuerySettingsParameterDetailSearchSchema.safeParse({ status: "pending" }).success).toBe(false);
});

test("approvals: the tab has no default, so the route picks the first visible tab", () => {
  expect(QuerySettingsApprovalSearchSchema.parse({})).toEqual({});
  for (const tab of ["mine", "submitted", "pending", "decided"] as const) {
    expect(QuerySettingsApprovalSearchSchema.parse({ tab })).toEqual({ tab });
  }
  expect(QuerySettingsApprovalSearchSchema.safeParse({ tab: "all" }).success).toBe(false);
});

test("workflows and templates: bounded search, and the template kind is notification only", () => {
  expect(QuerySettingsWorkflowSearchSchema.parse({ search: "cuti" })).toEqual({ search: "cuti" });
  expect(QuerySettingsWorkflowSearchSchema.safeParse({ search: "a".repeat(101) }).success).toBe(false);
  expect(QuerySettingsTemplateSearchSchema.parse({ search: "x", kind: "notification" })).toEqual({ search: "x", kind: "notification" });
  expect(QuerySettingsTemplateSearchSchema.safeParse({ kind: "email" }).success).toBe(false);
});

test("master data: active defaults to true, and company_id must be a GUID", () => {
  expect(QuerySettingsMasterDataSearchSchema.parse({})).toEqual({ active: true });
  expect(QuerySettingsMasterDataSearchSchema.parse({ active: "false", company_id: id, search: "kantor" })).toEqual({
    active: false,
    company_id: id,
    search: "kantor",
  });
  expect(QuerySettingsMasterDataSearchSchema.safeParse({ company_id: "x" }).success).toBe(false);
});

test("URL state maps to the generated query and omits empty values", () => {
  expect(toSettingsParameterQuery({})).toEqual({});
  expect(toSettingsParameterQuery({ search: "", owner_module: "leave", sensitive: false })).toEqual({ owner_module: "leave", sensitive: false });
  expect(toSettingsVersionQuery({ section: "versions" })).toEqual({});
  expect(toSettingsVersionQuery({ section: "history", scope_level: "company", scope_id: id, status: "ended" })).toEqual({
    scope_level: "company",
    scope_id: id,
    status: "ended",
  });
  expect(toSettingsWorkflowQuery({ search: "cuti" })).toEqual({ search: "cuti" });
  expect(toSettingsTemplateQuery({ search: "x", kind: "notification" })).toEqual({ search: "x", kind: "notification" });
});

test("no schema carries page or take: every Settings list is infinite (ui.md → List loading mode)", () => {
  for (const schema of [
    QuerySettingsParameterSearchSchema,
    QuerySettingsParameterDetailSearchSchema,
    QuerySettingsApprovalSearchSchema,
    QuerySettingsWorkflowSearchSchema,
    QuerySettingsTemplateSearchSchema,
    QuerySettingsMasterDataSearchSchema,
  ]) {
    expect("page" in schema.shape).toBe(false);
    expect("take" in schema.shape).toBe(false);
  }
});
