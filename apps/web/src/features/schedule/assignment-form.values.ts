import {
    RequestScheduleAssignmentCreateSchema,
    toRequestScheduleAssignmentCreate,
    type RequestScheduleAssignmentCreateFormValues,
} from "@hris/shared/schedule/assignment.schema";
import type { ScheduleAssignmentCreateCommand } from "./use.schedule-form";

/**
 * The form schema is the shared create schema. It is refined, and Zod 4 forbids `.omit()` on a refined schema, so the form
 * holds a placeholder `idempotency_key` that passes the UUID check. The session command adds the real key per attempt
 * (FS10, FS12), and `toAssignmentCreateCommand` drops the placeholder. Remove both when `@hris/shared` exports a form
 * schema without the key (ARC), as it did for the pattern forms.
 */
export const AssignmentFormSchema = RequestScheduleAssignmentCreateSchema;
export type AssignmentFormValues = RequestScheduleAssignmentCreateFormValues;
export const ASSIGNMENT_KEY_PLACEHOLDER = "00000000-0000-4000-8000-000000000000";

/** The panel starts at level Lokasi: a store roster follows the location of the store. */
export const assignmentFormDefaults = (): AssignmentFormValues => ({
    pattern_id: "",
    target_level: "LOCATION",
    target_id: "",
    valid_from: "",
    valid_until: "",
    idempotency_key: ASSIGNMENT_KEY_PLACEHOLDER,
});

/** The wire command without the key the form never owns. An empty target or end date is sent as `null`. */
export function toAssignmentCreateCommand(values: AssignmentFormValues): ScheduleAssignmentCreateCommand {
    const { idempotency_key, ...command } = toRequestScheduleAssignmentCreate(AssignmentFormSchema.parse(values));
    void idempotency_key;
    return command;
}
