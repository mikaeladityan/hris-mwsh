import { ScheduleAssignmentFormSchema, type ScheduleAssignmentFormValues } from "@hris/shared/schedule/assignment.schema";
import type { ScheduleAssignmentCreateCommand } from "./use.schedule-form";

/** The form schema is the shared one. It has no `idempotency_key`: the session command adds one per attempt (FS10, FS12). */
export const AssignmentFormSchema = ScheduleAssignmentFormSchema;
export type AssignmentFormValues = ScheduleAssignmentFormValues;

/** The panel starts at level Lokasi: a store roster follows the location of the store. */
export const assignmentFormDefaults = (): AssignmentFormValues => ({
    pattern_id: "",
    target_level: "LOCATION",
    target_id: "",
    valid_from: "",
    valid_until: "",
});

/** The wire command without the key the form never owns. An empty target or end date is sent as `null`. */
export function toAssignmentCreateCommand(values: AssignmentFormValues): ScheduleAssignmentCreateCommand {
    const parsed = AssignmentFormSchema.parse(values);
    return {
        pattern_id: parsed.pattern_id,
        target_level: parsed.target_level,
        target_id: parsed.target_id ? parsed.target_id : null,
        valid_from: parsed.valid_from,
        valid_until: parsed.valid_until ? parsed.valid_until : null,
    };
}
