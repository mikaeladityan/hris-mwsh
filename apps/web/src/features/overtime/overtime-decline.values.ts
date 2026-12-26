// The decline dialog of the employee (overtime ui.md → Forms): one optional note of 1 to 500 characters. The bound comes
// from `@hris/shared` (one source, FF02). An empty text means no note: the wire never gets `""` (it answers 422).
import { OvertimeNoteSchema } from "@hris/shared/overtime/common.schema";
import { z } from "zod";
import type { OvertimeDeclineCommand } from "./use.overtime";

const FormShape = z.object({ note: z.string() });

export type DeclineFormValues = z.input<typeof FormShape>;

export const declineFormDefaults = (): DeclineFormValues => ({ note: "" });

export const DeclineFormSchema = FormShape.superRefine((values, ctx) => {
    const text = values.note.trim();
    if (text === "") return;
    const note = OvertimeNoteSchema.safeParse(text);
    if (!note.success) for (const issue of note.error.issues) ctx.addIssue({ code: "custom", path: ["note"], message: issue.message });
});

/** The decline command without its key. `expected_version` is the `row_version` that the page loaded. */
export function toDeclineBody(values: DeclineFormValues, expectedVersion: number): OvertimeDeclineCommand {
    const note = values.note.trim();
    return note === "" ? { expected_version: expectedVersion } : { expected_version: expectedVersion, note };
}
