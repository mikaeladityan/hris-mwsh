import { z } from "zod";
import { zQueryBool } from "../lib/boundary.js";
import type { ContractQuery } from "../lib/contract.ts";
import { SettingsGuidSchema } from "./common.schema.js";

// URL filter state of the Settings lists (docs/modules/settings/ui.md → List state in the URL).
// Every Settings list is infinite (Q18), so no schema has `page` or `take`. The bounds copy
// packages/contract/openapi/paths/settings.yaml. The route parses these with `parseListSearch` (FD04).

const SearchTextSchema = z.string({ message: "Pencarian harus berupa teks" }).trim().max(100, "Pencarian maksimal 100 karakter");

const SCOPE_LEVELS = ["global", "company", "location", "division", "position", "employee_type", "leave_type", "employee"] as const;
const VERSION_STATUSES = ["scheduled", "effective", "ended", "cancelled"] as const;

export const QuerySettingsParameterSearchSchema = z.object({
  search: SearchTextSchema.optional(),
  owner_module: z.string({ message: "Modul harus berupa teks" }).trim().max(50, "Modul maksimal 50 karakter").optional(),
  sensitive: zQueryBool.optional(),
});
export type QuerySettingsParameterSearchDTO = z.infer<typeof QuerySettingsParameterSearchSchema>;

export const QuerySettingsParameterDetailSearchSchema = z.object({
  section: z.enum(["versions", "history"]).default("versions"),
  scope_level: z.enum(SCOPE_LEVELS).optional(),
  scope_id: SettingsGuidSchema.optional(),
  status: z.enum(VERSION_STATUSES).optional(),
});
export type QuerySettingsParameterDetailSearchDTO = z.infer<typeof QuerySettingsParameterDetailSearchSchema>;

/** `tab` has no default: the first visible tab depends on the permissions of the account. */
export const QuerySettingsApprovalSearchSchema = z.object({
  tab: z.enum(["mine", "submitted", "pending", "decided"]).optional(),
});
export type QuerySettingsApprovalSearchDTO = z.infer<typeof QuerySettingsApprovalSearchSchema>;

export const QuerySettingsWorkflowSearchSchema = z.object({
  search: SearchTextSchema.optional(),
});
export type QuerySettingsWorkflowSearchDTO = z.infer<typeof QuerySettingsWorkflowSearchSchema>;

export const QuerySettingsTemplateSearchSchema = z.object({
  search: SearchTextSchema.optional(),
  kind: z.enum(["notification"]).optional(),
});
export type QuerySettingsTemplateSearchDTO = z.infer<typeof QuerySettingsTemplateSearchSchema>;

export const QuerySettingsMasterDataSearchSchema = z.object({
  search: SearchTextSchema.optional(),
  active: zQueryBool.default(true),
  company_id: SettingsGuidSchema.optional(),
});
export type QuerySettingsMasterDataSearchDTO = z.infer<typeof QuerySettingsMasterDataSearchSchema>;

// URL state → the generated query of the list it feeds. Empty text is omitted. `page` and `take` come from the infinite feed.
const textOnly = (search: string | undefined) => (search ? { search } : {});

export const toSettingsParameterQuery = (state: QuerySettingsParameterSearchDTO) =>
  ({
    ...textOnly(state.search),
    ...(state.owner_module ? { owner_module: state.owner_module } : {}),
    ...(state.sensitive !== undefined ? { sensitive: state.sensitive } : {}),
  }) satisfies ContractQuery<"/api/app/settings/parameters", "get">;

export const toSettingsVersionQuery = (state: QuerySettingsParameterDetailSearchDTO) =>
  ({
    ...(state.scope_level ? { scope_level: state.scope_level } : {}),
    ...(state.scope_id ? { scope_id: state.scope_id } : {}),
    ...(state.status ? { status: state.status } : {}),
  }) satisfies ContractQuery<"/api/app/settings/parameters/{key}/versions", "get">;

export const toSettingsWorkflowQuery = (state: QuerySettingsWorkflowSearchDTO) =>
  ({ ...textOnly(state.search) }) satisfies ContractQuery<"/api/app/settings/workflows", "get">;

export const toSettingsTemplateQuery = (state: QuerySettingsTemplateSearchDTO) =>
  ({
    ...textOnly(state.search),
    ...(state.kind ? { kind: state.kind } : {}),
  }) satisfies ContractQuery<"/api/app/settings/templates", "get">;
