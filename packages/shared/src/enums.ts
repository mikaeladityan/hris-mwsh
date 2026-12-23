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
export const Religions = [
  "ISLAM",
  "CHRISTIAN",
  "CATHOLIC",
  "HINDU",
  "BUDDHIST",
  "CONFUCIAN",
  "OTHERS",
] as const satisfies readonly ContractSchema<"Religion">[];
export const MaritalStatuses = ["SINGLE", "MARRIED", "DIVORCED", "WIDOWED"] as const satisfies readonly ContractSchema<"MaritalStatus">[];
export const BloodTypes = ["A", "B", "AB", "O"] as const satisfies readonly ContractSchema<"BloodType">[];
export const EmployeeImportSources = ["HRIS_TEMPLATE", "TALENTA"] as const satisfies readonly ContractSchema<"EmployeeImportSource">[];
export const EmployeeImportStatuses = [
  "STAGED",
  "SUBMITTED",
  "APPROVED",
  "PUBLISHING",
  "PUBLISHED",
  "REJECTED",
  "CANCELLED",
  "FAILED",
  "EXPIRED",
] as const satisfies readonly ContractSchema<"EmployeeImportStatus">[];
export const EmployeeImportRowStates = ["READY", "DUPLICATE", "ERROR"] as const satisfies readonly ContractSchema<"EmployeeImportRowState">[];
export const EmployeeImportRowFilters = ["all", "error", "warning", "duplicate", "ready"] as const satisfies readonly ContractSchema<"EmployeeImportRowFilter">[];
export const EmployeeImportFailures = [
  "ROW_INVALID",
  "EMAIL_TAKEN",
  "LOCATION_INVALID",
  "JABATAN_NOT_ASSIGNABLE",
  "UPLOADER_UNAVAILABLE",
  "SCOPE_LOST",
  "CONTENT_CHANGED",
  "ROW_LIMIT",
  "TIMEOUT",
  "LOCK_TIMEOUT",
  "INTERNAL",
  "NUMBER_TAKEN",
  "JABATAN_CREATE_FORBIDDEN",
] as const satisfies readonly ContractSchema<"EmployeeImportFailure">[];
export const EmployeeImportIssueCodes = [
  "REQUIRED",
  "FORMULA_CHARACTER",
  "TOO_LONG",
  "INVALID_VALUE",
  "INVALID_EMAIL",
  "EMAIL_RESERVED_DOMAIN",
  "EMAIL_TAKEN",
  "INVALID_DATE",
  "RESIGN_BEFORE_JOIN",
  "INVALID_PHONE",
  "INVALID_NIK",
  "INVALID_NUMBER_FORMAT",
  "NUMBER_GENERATED_SHAPE",
  "NUMBER_REPEATED_IN_FILE",
  "COMPANY_NOT_FOUND",
  "DIVISION_NOT_FOUND",
  "LOCATION_NOT_FOUND",
  "LOCATION_COMPANY_MISMATCH",
  "EMPLOYEE_TYPE_NOT_FOUND",
  "WORK_ARRANGEMENT_NOT_FOUND",
  "JABATAN_NOT_ASSIGNABLE",
  "JABATAN_CREATE_FORBIDDEN",
  "NEW_POSITION_LIMIT",
  "NEW_POSITION",
  "NEW_JABATAN",
  "VALUE_UNMAPPED",
  "MANAGER_NOT_FOUND",
  "POSSIBLE_DUPLICATE_PERSON",
  "USERNAME_NOT_GENERATED",
] as const satisfies readonly ContractSchema<"EmployeeImportIssueCode">[];
export const EmployeeImportColumns = [
  "company_code",
  "employee_number",
  "full_name",
  "preferred_name",
  "email",
  "join_date",
  "resign_date",
  "birth_date",
  "birth_place",
  "gender",
  "religion",
  "marital_status",
  "blood_type",
  "nik",
  "phone",
  "personal_email",
  "address_id_card",
  "address_residential",
  "division",
  "position",
  "location_code",
  "employee_type",
  "work_arrangement",
  "manager_number",
  "grade",
  "employee_class",
  "job_level",
] as const satisfies readonly ContractSchema<"EmployeeImportColumn">[];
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
