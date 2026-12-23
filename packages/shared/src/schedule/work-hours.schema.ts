import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import { ScheduleGuidSchema, ScheduleIdempotencyKeySchema } from "./common.schema.js";
import { ScheduleTargetLevels, toRequestScheduleAssignmentCreate } from "./assignment.schema.js";
import { SchedulePatternFormBaseSchema, toRequestSchedulePatternCreate, versionContentIssues } from "./pattern.schema.js";

// The quick form "Atur Jam Kerja" (BR57, AC123 to AC125). The web server turns a group into one pattern create and
// one assignment create for each target, in order, with a key derived from the form key, the group, and the step.
// This form has no request type of its own: it composes the pattern and assignment forms, which keep their
// `satisfies` checks. Zod is for the form only (AGENTS.md).

export const ScheduleWorkHoursPatternTypes = ["FIXED", "SHIFT"] as const;
export const ScheduleWorkHoursMaxGroups = 10;
export const ScheduleWorkHoursMaxTargets = 50;

// The unrefined base of one group stays exported for `.extend` (FF02). The group holds the pattern fields except the
// company (it is a field of the page), and the targets of its assignments.
export const ScheduleWorkHoursGroupBaseSchema = SchedulePatternFormBaseSchema.omit({ company_id: true, pattern_type: true }).extend({
  pattern_type: z.enum(ScheduleWorkHoursPatternTypes, { message: "Tipe jam kerja tidak valid" }),
  target_level: z.enum(ScheduleTargetLevels, { message: "Level target tidak valid" }),
  // Empty for the level COMPANY (the company is the one of the page); one or more ids for every other level.
  target_ids: z.array(ScheduleGuidSchema).max(ScheduleWorkHoursMaxTargets, "Maksimal 50 target"),
});

export const ScheduleWorkHoursGroupSchema = ScheduleWorkHoursGroupBaseSchema.superRefine((value, ctx) => {
  versionContentIssues(value, ctx);
  if (value.target_level === "COMPANY" && value.target_ids.length > 0) {
    ctx.addIssue({ code: "custom", path: ["target_ids"], message: "Level perusahaan tidak punya target" });
  }
  if (value.target_level !== "COMPANY" && value.target_ids.length === 0) {
    ctx.addIssue({ code: "custom", path: ["target_ids"], message: "Pilih minimal satu target" });
  }
  if (new Set(value.target_ids).size !== value.target_ids.length) {
    ctx.addIssue({ code: "custom", path: ["target_ids"], message: "Target tidak boleh dobel" });
  }
});
export type ScheduleWorkHoursGroupFormValues = z.input<typeof ScheduleWorkHoursGroupSchema>;

export const ScheduleWorkHoursFormBaseSchema = z
  .object({
    idempotency_key: ScheduleIdempotencyKeySchema,
    company_id: ScheduleGuidSchema,
    groups: z.array(ScheduleWorkHoursGroupSchema).min(1, "Tambah minimal satu kelompok").max(ScheduleWorkHoursMaxGroups, "Maksimal 10 kelompok"),
  })
  .strict();
// Two groups never share a pattern name in one company (BR1, case-insensitive).
export const ScheduleWorkHoursFormSchema = ScheduleWorkHoursFormBaseSchema.superRefine((value, ctx) => {
  const seen = new Set<string>();
  value.groups.forEach((group, index) => {
    const key = group.name.trim().toLowerCase();
    if (seen.has(key)) ctx.addIssue({ code: "custom", path: ["groups", index, "name"], message: "Nama kelompok tidak boleh sama" });
    seen.add(key);
  });
});
export type ScheduleWorkHoursFormValues = z.input<typeof ScheduleWorkHoursFormSchema>;

// The requests that the web server sends for one group. The key of each call is derived by the caller (BR57).
type WorkHoursGroup = z.output<typeof ScheduleWorkHoursGroupSchema>;

export const toWorkHoursPatternRequest = (group: WorkHoursGroup, companyId: string, idempotencyKey: string) =>
  toRequestSchedulePatternCreate({
    name: group.name,
    company_id: companyId,
    pattern_type: group.pattern_type,
    valid_from: group.valid_from,
    days: group.days,
    cycle_weeks: group.cycle_weeks,
    cycle_anchor: group.cycle_anchor,
    shifts: group.shifts,
    substitute_start: group.substitute_start,
    substitute_end: group.substitute_end,
    idempotency_key: idempotencyKey,
  }) satisfies ContractSchema<"RequestSchedulePatternCreate">;

/** One assignment for one target of the group. The level COMPANY has no target id. */
export const toWorkHoursAssignmentRequest = (group: WorkHoursGroup, patternId: string, targetId: string | null, idempotencyKey: string) =>
  toRequestScheduleAssignmentCreate({
    pattern_id: patternId,
    target_level: group.target_level,
    target_id: targetId ?? "",
    valid_from: group.valid_from,
    idempotency_key: idempotencyKey,
  }) satisfies ContractSchema<"RequestScheduleAssignmentCreate">;
