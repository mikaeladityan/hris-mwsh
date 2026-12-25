import { z } from "zod";
import { EmployeeDateSchema, EmployeeGuidSchema, EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import { zInstant } from "../lib/instant.js";
import { zBoundedText } from "../lib/text.js";
import { ScheduleTimeSchema } from "../schedule/common.schema.js";

// Field pieces that the Permohonan forms share. They copy the bounds of
// packages/contract/openapi/components/permohonan.yaml. Messages are Indonesian (FU08).
// An empty optional field is a missing key on the wire: the form converts "" to `undefined` before the call (no coerce).

export const PermohonanGuidSchema = EmployeeGuidSchema;
export const PermohonanDateSchema = EmployeeDateSchema;
export const PermohonanIdempotencyKeySchema = EmployeeIdempotencyKeySchema;
export const PermohonanTimeSchema = ScheduleTimeSchema;

export const PERMOHONAN_FORM_KINDS = ["TIME_OFF", "DAY_CHANGE", "ATTENDANCE"] as const;

export const PermohonanKindSchema = z.enum(PERMOHONAN_FORM_KINDS, { message: "Jenis permohonan tidak valid" });

export const PermohonanDayPartSchema = z.enum(["FULL", "MORNING", "AFTERNOON"], { message: "Bagian hari tidak valid" });

export const PermohonanDayChangeKindSchema = z.enum(["DAY_OFF", "CUSTOM_HOURS"], { message: "Jenis perubahan hari tidak valid" });

export const PermohonanAttendanceKindSchema = z.enum(
  ["FORGOT_CLOCK_IN", "FORGOT_CLOCK_OUT", "DEVICE_OR_NETWORK_FAILURE", "LATE_REASON", "EARLY_LEAVE_REASON", "OUT_OF_ZONE_REVIEW"],
  { message: "Jenis koreksi absensi tidak valid" },
);

/** An instant with seconds and with a zone or an offset (`date-time`). The form converts the local time before the call. */
export const PermohonanInstantSchema = zInstant("Waktu tidak valid");

/** The free text of the form: 1 to 1,000 characters. */
export const PermohonanReasonSchema = zBoundedText({
  type: "Alasan harus berupa teks",
  min: 1,
  minMessage: "Alasan wajib diisi",
  max: 1000,
  maxMessage: "Alasan maksimal 1.000 karakter",
});

/** The reason of HR for a request on behalf of an employee: 10 to 1,000 characters (BR11). */
export const PermohonanOnBehalfReasonSchema = zBoundedText({
  type: "Alasan harus berupa teks",
  min: 10,
  minMessage: "Alasan minimal 10 karakter",
  max: 1000,
  maxMessage: "Alasan maksimal 1.000 karakter",
});

/** The optional note of a decision: 1 to 500 characters. */
export const PermohonanNoteSchema = zBoundedText({
  type: "Catatan harus berupa teks",
  min: 1,
  minMessage: "Catatan tidak boleh kosong",
  max: 500,
  maxMessage: "Catatan maksimal 500 karakter",
});

/** The precondition of a decision: the step the approver saw, 1 to 11. */
export const PermohonanStepOrderSchema = z
  .number({ message: "Langkah harus berupa angka" })
  .int("Langkah harus bilangan bulat")
  .min(1, "Langkah minimal 1")
  .max(11, "Langkah maksimal 11");

/** The fields of each kind. A field of another kind gives 422 on the server, so the form rejects it first. */
export const PERMOHONAN_KIND_FIELDS = {
  TIME_OFF: ["leave_type_id", "start_date", "end_date", "day_part"],
  DAY_CHANGE: ["work_date", "change_kind", "custom_start", "custom_end"],
  ATTENDANCE: ["work_date", "attendance_kind", "proposed_in", "proposed_out"],
} as const;

export const PERMOHONAN_REQUIRED_FIELDS = {
  TIME_OFF: ["leave_type_id", "start_date"],
  DAY_CHANGE: ["work_date", "change_kind"],
  ATTENDANCE: ["work_date", "attendance_kind"],
} as const;

type KindField = (typeof PERMOHONAN_KIND_FIELDS)[keyof typeof PERMOHONAN_KIND_FIELDS][number];
const ALL_KIND_FIELDS: readonly KindField[] = [
  "leave_type_id", "start_date", "end_date", "day_part", "work_date", "change_kind", "custom_start", "custom_end",
  "attendance_kind", "proposed_in", "proposed_out",
];

export interface PermohonanKindValues extends Partial<Record<KindField, unknown>> {
  kind: (typeof PERMOHONAN_FORM_KINDS)[number];
}

/** The per-kind checks of the create and preview forms. The API repeats them and stays the authority. */
export const refineByKind = (values: PermohonanKindValues, ctx: z.RefinementCtx): void => {
  const allowed: readonly string[] = PERMOHONAN_KIND_FIELDS[values.kind];
  for (const field of PERMOHONAN_REQUIRED_FIELDS[values.kind]) {
    if (values[field] === undefined) ctx.addIssue({ code: "custom", path: [field], message: "Wajib diisi" });
  }
  for (const field of ALL_KIND_FIELDS) {
    if (values[field] !== undefined && !allowed.includes(field)) {
      ctx.addIssue({ code: "custom", path: [field], message: "Kolom ini tidak dipakai untuk jenis permohonan ini" });
    }
  }
  const start = values.start_date;
  const end = values.end_date;
  if (typeof start === "string" && typeof end === "string" && end < start) {
    ctx.addIssue({ code: "custom", path: ["end_date"], message: "Tanggal selesai tidak boleh sebelum tanggal mulai" });
  }
  if (values.kind === "DAY_CHANGE") {
    const custom = values.change_kind === "CUSTOM_HOURS";
    for (const field of ["custom_start", "custom_end"] as const) {
      if (custom && values[field] === undefined) ctx.addIssue({ code: "custom", path: [field], message: "Jam wajib diisi" });
      if (!custom && values[field] !== undefined) ctx.addIssue({ code: "custom", path: [field], message: "Jam hanya untuk jam kerja khusus" });
    }
  }
};
