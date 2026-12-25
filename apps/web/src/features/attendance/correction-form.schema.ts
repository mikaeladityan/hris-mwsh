import { z } from "zod";
import { RequestAttendanceCorrectionFieldsSchema } from "@hris/shared/attendance/correction.schema";
import type { CorrectionCommand } from "./use.attendance-commands";
import { localToInstant } from "@/lib/local-time";

// Form of the side panel "Ubah Waktu" (attendance ui.md → Forms). It extends the unrefined base of `@hris/shared`: HR types a
// local date and time of the record zone, and the converter makes the instant of the wire. The row version and the
// idempotency key are not fields of the form: the page holds the version, and the outcome layer adds the key (FS10).
export const CorrectionFormSchema = RequestAttendanceCorrectionFieldsSchema.omit({
  new_time: true,
  row_version: true,
  idempotency_key: true,
})
  .extend({
    date: z.iso.date("Tanggal tidak valid"),
    time: z.string().regex(/^([01]\d|2[0-3]):[0-5]\d$/, "Jam harus berformat JJ:MM, misalnya 09:30"),
  })
  .superRefine((values, ctx) => {
    const isBreak = values.target === "BREAK_START" || values.target === "BREAK_END";
    if (isBreak && values.break_id === undefined) ctx.addIssue({ code: "custom", path: ["break_id"], message: "Istirahat wajib dipilih" });
    if (!isBreak && values.break_id !== undefined) {
      ctx.addIssue({ code: "custom", path: ["break_id"], message: "Istirahat hanya untuk koreksi istirahat" });
    }
  });
export type CorrectionFormValues = z.input<typeof CorrectionFormSchema>;

/** The schema of one panel: it also checks that the date and the time exist in the zone of the record. */
export const correctionFormSchemaFor = (timeZone: string) =>
  CorrectionFormSchema.superRefine((values, ctx) => {
    if (localToInstant(values.date, values.time, timeZone) === null) {
      ctx.addIssue({ code: "custom", path: ["time"], message: "Tanggal atau jam tidak valid" });
    }
  });

/** The wire command without its key. `null` when the date and time do not exist in the zone (the panel shows the field error). */
export function toCorrectionCommand(
  values: z.output<typeof CorrectionFormSchema>,
  context: { timeZone: string; rowVersion: number },
): CorrectionCommand | null {
  const newTime = localToInstant(values.date, values.time, context.timeZone);
  if (newTime === null) return null;
  return {
    target: values.target,
    ...(values.break_id === undefined ? {} : { break_id: values.break_id }),
    new_time: newTime,
    reason: values.reason,
    row_version: context.rowVersion,
  };
}
