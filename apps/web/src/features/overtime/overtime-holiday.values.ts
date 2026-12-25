// The decision form of the holiday work dialog (overtime ui.md → Forms; BR11). `REFUSE` needs a note of 10 to 500 characters.
// `APPROVE` takes an optional note of 1 to 500 characters. The bounds come from `@hris/shared` (FF02). No `z.coerce` (FF04).
import { OVERTIME_REFUSE_NOTE_MIN, OvertimeNoteSchema } from "@hris/shared/overtime/common.schema";
import { z } from "zod";
import type { OvertimeHolidayDecisionDTO } from "@/lib/contract-types";
import type { OvertimeHolidayDecisionCommand } from "./use.overtime";

const FormShape = z.object({ note: z.string() });

export type HolidayDecisionFormValues = z.input<typeof FormShape>;

export const holidayDecisionDefaults = (): HolidayDecisionFormValues => ({ note: "" });

export const holidayDecisionSchema = (decision: OvertimeHolidayDecisionDTO) =>
    FormShape.superRefine((values, ctx) => {
        const text = values.note.trim();
        if (text === "") {
            if (decision === "REFUSE") ctx.addIssue({ code: "custom", path: ["note"], message: "Catatan wajib diisi saat menolak" });
            return;
        }
        const note = OvertimeNoteSchema.safeParse(text);
        if (!note.success) for (const issue of note.error.issues) ctx.addIssue({ code: "custom", path: ["note"], message: issue.message });
        else if (decision === "REFUSE" && [...text].length < OVERTIME_REFUSE_NOTE_MIN) {
            ctx.addIssue({ code: "custom", path: ["note"], message: `Catatan minimal ${OVERTIME_REFUSE_NOTE_MIN} karakter` });
        }
    });

/** The command without its key. `expected_proposal_revision` is the `proposal_revision` that the row showed. */
export function toHolidayDecisionBody(
    decision: OvertimeHolidayDecisionDTO,
    values: HolidayDecisionFormValues,
    expectedProposalRevision: number,
): OvertimeHolidayDecisionCommand {
    const note = values.note.trim();
    return note === ""
        ? { decision, expected_proposal_revision: expectedProposalRevision }
        : { decision, expected_proposal_revision: expectedProposalRevision, note };
}
