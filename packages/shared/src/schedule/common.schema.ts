import { z } from "zod";
import { EmployeeDateSchema, EmployeeGuidSchema, EmployeeIdempotencyKeySchema, EmployeeReasonSchema } from "../employee/common.schema.js";

// Field pieces that the Schedule forms share. They copy the bounds of packages/contract/openapi/components/schedule.yaml.
// Messages are Indonesian (FU08). A form time is `HH:MM`, or "" while the user leaves it empty.

export const ScheduleGuidSchema = EmployeeGuidSchema;
export const ScheduleDateSchema = EmployeeDateSchema;
export const ScheduleIdempotencyKeySchema = EmployeeIdempotencyKeySchema;
export const ScheduleReasonSchema = EmployeeReasonSchema;

/** `HH:MM` on a 24-hour clock (the contract `ScheduleTime`). */
export const ScheduleTimeSchema = z
  .string({ message: "Jam harus berupa teks" })
  .regex(/^([01][0-9]|2[0-3]):[0-5][0-9]$/, "Jam tidak valid (format JJ:MM)");

/** A form time that may stay empty. */
export const ScheduleOptionalTimeSchema = z.union([z.literal(""), ScheduleTimeSchema]);

/** The bound of the contract for the periods of one date (BR62, split shifts). */
export const ScheduleMaxPeriods = 3;

export const SchedulePeriodNoSchema = z
  .number({ message: "Nomor periode harus berupa angka" })
  .int("Nomor periode tidak valid")
  .min(1, "Nomor periode minimal 1")
  .max(ScheduleMaxPeriods, "Maksimal 3 periode dalam satu hari");

export const ScheduleRowVersionSchema = z
  .number({ message: "Versi data harus berupa angka" })
  .int("Versi data tidak valid")
  .min(1, "Versi data tidak valid");

export const ScheduleBreakMinutesSchema = z
  .number({ message: "Istirahat harus berupa angka" })
  .int("Istirahat harus bilangan bulat")
  .min(0, "Istirahat tidak boleh negatif")
  .max(1440, "Istirahat maksimal 1440 menit");

/** An empty optional form time becomes `null` on the wire. */
export const timeOrNull = (value: string | undefined): string | null => (value === undefined || value === "" ? null : value);

/** Minutes after midnight of a valid `HH:MM`. A caller checks the format first. */
export const minutesOfDay = (time: string): number => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));
