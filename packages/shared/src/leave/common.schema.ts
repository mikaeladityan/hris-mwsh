import { z } from "zod";
import { EmployeeGuidSchema, EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import { zBoundedText } from "../lib/text.js";

// Field pieces that the Leave forms share. They copy the bounds of packages/contract/openapi/components/leave.yaml.
// Messages are Indonesian (FU08).

export const LeaveGuidSchema = EmployeeGuidSchema;
export const LeaveIdempotencyKeySchema = EmployeeIdempotencyKeySchema;

export const LeaveBucketSchema = z.enum(["ANNUAL", "COMPENSATORY"], { message: "Jenis saldo tidak valid" });
export const LeaveDeductsSchema = z.enum(["NONE", "ANNUAL", "COMPENSATORY"], { message: "Pemotongan saldo tidak valid" });
export const LeaveDocumentRuleSchema = z.enum(["NEVER", "FROM_NTH_DAY", "ALWAYS"], { message: "Aturan lampiran tidak valid" });
export const LeaveCountBasisSchema = z.enum(["WORK_DAYS", "CALENDAR_DAYS"], { message: "Dasar hitung tidak valid" });
export const LeaveEligibleGenderSchema = z.enum(["FEMALE"], { message: "Jenis kelamin tidak valid" });

/** The reason of an adjustment: 10 to 1,000 characters. */
export const LeaveAdjustmentReasonSchema = zBoundedText({
  type: "Alasan harus berupa teks",
  min: 10,
  minMessage: "Alasan minimal 10 karakter",
  max: 1000,
  maxMessage: "Alasan maksimal 1.000 karakter",
});

/** Days of one adjustment: steps of 0.5, not 0, between -1,000 and 1,000. */
export const LeaveAdjustmentDaysSchema = z
  .number({ message: "Hari harus berupa angka" })
  .min(-1000, "Hari minimal -1.000")
  .max(1000, "Hari maksimal 1.000")
  .refine((days) => Number.isInteger(days * 2), "Hari harus kelipatan 0,5")
  .refine((days) => days !== 0, "Hari tidak boleh 0");

export const LeaveTypeCodeSchema = zBoundedText({
  type: "Kode harus berupa teks",
  min: 1,
  minMessage: "Kode wajib diisi",
  max: 20,
  maxMessage: "Kode maksimal 20 karakter",
});

export const LeaveTypeNameSchema = zBoundedText({
  type: "Nama harus berupa teks",
  min: 1,
  minMessage: "Nama wajib diisi",
  max: 200,
  maxMessage: "Nama maksimal 200 karakter",
});

export const LeaveTypeSortOrderSchema = z
  .number({ message: "Urutan harus berupa angka" })
  .int("Urutan harus bilangan bulat")
  .min(0, "Urutan minimal 0")
  .max(9999, "Urutan maksimal 9.999");
