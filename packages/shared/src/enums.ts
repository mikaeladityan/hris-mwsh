import type { ContractSchema } from "./lib/contract.ts";

// Runtime lists for the forms and filters. The type of each entry is the spec enum of `@hris/contract`:
// a value that leaves the spec breaks the line below at type check (ADR 0032 §5).
export const STATUS = ["PENDING", "ACTIVE", "SUSPENDED"] as const satisfies readonly ContractSchema<"Status">[];
export const LogActivities = ["CREATE", "UPDATE", "DELETE", "CLEAN", "LOGIN", "LOGOUT"] as const satisfies readonly ContractSchema<"LogActivity">[];
