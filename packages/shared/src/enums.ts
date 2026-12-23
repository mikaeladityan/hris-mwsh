import type { ContractSchema } from "./lib/contract.ts";

// Runtime lists for the forms and filters. The type of each entry is the spec enum of `@hris/contract`:
// a value that leaves the spec breaks the line below at type check (ADR 0032 §5).
export const STATUS = ["PENDING", "ACTIVE", "SUSPENDED"] as const satisfies readonly ContractSchema<"Status">[];
export const EmployeeStatuses = [
  "DRAFT",
  "PRE_ONBOARDING",
  "ACTIVE",
  "SUSPENDED",
  "OFFBOARDING",
  "INACTIVE",
  "CANCELLED",
] as const satisfies readonly ContractSchema<"EmployeeStatus">[];
export const Genders = ["MALE", "FEMALE"] as const satisfies readonly ContractSchema<"Gender">[];
export const ContractCategories = ["PERMANENT", "FIXED_TERM", "OTHER"] as const satisfies readonly ContractSchema<"ContractCategory">[];
export const LogActivities = ["CREATE", "UPDATE", "DELETE", "CLEAN", "LOGIN", "LOGOUT"] as const satisfies readonly ContractSchema<"LogActivity">[];
export const AnnouncementVersionStatuses = [
  "DRAFT",
  "SCHEDULED",
  "PUBLISHED",
  "SUPERSEDED",
  "EXPIRED",
  "ARCHIVED",
] as const satisfies readonly ContractSchema<"AnnouncementVersionStatus">[];
export const AnnouncementAudienceModes = ["filters", "employees"] as const satisfies readonly ContractSchema<"AnnouncementAudienceMode">[];
export const CalendarEffects = ["OFF", "WORK", "HALF"] as const satisfies readonly ContractSchema<"CalendarEffect">[];
export const CalendarChangeActions = ["ADD", "MOVE", "REMOVE", "CHANGE"] as const satisfies readonly ContractSchema<"CalendarChangeAction">[];
export const CalendarChangeScopes = ["waiting_me", "mine", "decided"] as const satisfies readonly ContractSchema<"CalendarChangeScope">[];
export const PrivacyNoticeStatuses = ["DRAFT", "IN_REVIEW", "PUBLISHED"] as const satisfies readonly ContractSchema<"PrivacyNoticeStatus">[];
export const PrivacyNoticeScopes = ["all", "waiting_me"] as const satisfies readonly ContractSchema<"PrivacyNoticeScope">[];
