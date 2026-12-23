import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import { AttendanceNoteSchema } from "./common.schema.js";

// Form of the step "Catatan Absen" (docs/modules/attendance/ui.md → Forms). The server asks for it with 422
// `NOTE_REQUIRED` (BR48). The punch itself is multipart: the web function adds the photo and the other fields.
export const AttendancePunchNoteSchema = z.object({ note: AttendanceNoteSchema }).strict();
export type AttendancePunchNoteFormValues = z.input<typeof AttendancePunchNoteSchema>;

export const toAttendancePunchNote = (values: z.output<typeof AttendancePunchNoteSchema>) => ({
  note: values.note satisfies ContractSchema<"AttendanceNote">,
});
