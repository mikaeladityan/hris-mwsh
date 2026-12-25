import { z } from "zod";
import { CHANGED_FIELD_MESSAGE } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";
import {
  LeaveAdjustmentDaysSchema,
  LeaveAdjustmentReasonSchema,
  LeaveBucketSchema,
  LeaveCountBasisSchema,
  LeaveDeductsSchema,
  LeaveDocumentRuleSchema,
  LeaveEligibleGenderSchema,
  LeaveGuidSchema,
  LeaveIdempotencyKeySchema,
  LeaveTypeCodeSchema,
  LeaveTypeNameSchema,
  LeaveTypeSortOrderSchema,
} from "./common.schema.js";

// Forms of the Leave module (docs/modules/leave/api.md): the adjustment panel, the CSV adjustment wizard, and the
// leave type panel. No schema has a cross-field refinement except the update, so each create form is its own base.
// `...FieldsSchema` is the unrefined base of the update: `.pick`, `.omit`, and `.partial` throw on a refined schema (L397).

export const RequestLeaveAdjustmentSchema = z
  .object({
    bucket: LeaveBucketSchema,
    days: LeaveAdjustmentDaysSchema,
    reason: LeaveAdjustmentReasonSchema,
    idempotency_key: LeaveIdempotencyKeySchema,
  })
  .strict();
export type RequestLeaveAdjustmentFormValues = z.input<typeof RequestLeaveAdjustmentSchema>;
export const toRequestLeaveAdjustment = (values: z.output<typeof RequestLeaveAdjustmentSchema>) =>
  ({
    bucket: values.bucket,
    days: values.days,
    reason: values.reason,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestLeaveAdjustment">;

/** Step 1 of the wizard. The file is held apart by the form and goes in the multipart body next to `reason`. */
export const LeaveAdjustmentImportPreviewFieldsSchema = z.object({ reason: LeaveAdjustmentReasonSchema }).strict();
export type LeaveAdjustmentImportPreviewFormValues = z.input<typeof LeaveAdjustmentImportPreviewFieldsSchema>;
export const toLeaveAdjustmentImportPreviewFields = (values: z.output<typeof LeaveAdjustmentImportPreviewFieldsSchema>) =>
  ({ reason: values.reason }) satisfies Omit<ContractSchema<"RequestLeaveAdjustmentImportPreview">, "file">;

export const RequestLeaveAdjustmentImportExecuteSchema = z.object({ import_id: LeaveGuidSchema }).strict();
export const toRequestLeaveAdjustmentImportExecute = (values: z.output<typeof RequestLeaveAdjustmentImportExecuteSchema>) =>
  ({ import_id: values.import_id }) satisfies ContractSchema<"RequestLeaveAdjustmentImportExecute">;

export const RequestLeaveTypeCreateSchema = z
  .object({
    code: LeaveTypeCodeSchema,
    name: LeaveTypeNameSchema,
    sort_order: LeaveTypeSortOrderSchema.optional(),
    deducts: LeaveDeductsSchema,
    paid: z.boolean({ message: "Pilih berbayar atau tidak" }),
    document_rule: LeaveDocumentRuleSchema,
    count_basis: LeaveCountBasisSchema,
    allows_half_day: z.boolean({ message: "Pilih izinkan setengah hari atau tidak" }),
    excuses_attendance: z.boolean({ message: "Pilih membebaskan absensi atau tidak" }),
    eligible_gender: LeaveEligibleGenderSchema.optional(),
    idempotency_key: LeaveIdempotencyKeySchema,
  })
  .strict();
export type RequestLeaveTypeCreateFormValues = z.input<typeof RequestLeaveTypeCreateSchema>;
export const toRequestLeaveTypeCreate = (values: z.output<typeof RequestLeaveTypeCreateSchema>) =>
  ({
    code: values.code,
    name: values.name,
    ...(values.sort_order === undefined ? {} : { sort_order: values.sort_order }),
    deducts: values.deducts,
    paid: values.paid,
    document_rule: values.document_rule,
    count_basis: values.count_basis,
    allows_half_day: values.allows_half_day,
    excuses_attendance: values.excuses_attendance,
    ...(values.eligible_gender === undefined ? {} : { eligible_gender: values.eligible_gender }),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestLeaveTypeCreate">;

/** `code` is not changeable (422). `eligible_gender: null` clears the restriction. */
export const RequestLeaveTypeUpdateFieldsSchema = z
  .object({
    name: LeaveTypeNameSchema.optional(),
    sort_order: LeaveTypeSortOrderSchema.optional(),
    deducts: LeaveDeductsSchema.optional(),
    paid: z.boolean({ message: "Pilih berbayar atau tidak" }).optional(),
    document_rule: LeaveDocumentRuleSchema.optional(),
    count_basis: LeaveCountBasisSchema.optional(),
    allows_half_day: z.boolean({ message: "Pilih izinkan setengah hari atau tidak" }).optional(),
    excuses_attendance: z.boolean({ message: "Pilih membebaskan absensi atau tidak" }).optional(),
    eligible_gender: LeaveEligibleGenderSchema.nullable().optional(),
    idempotency_key: LeaveIdempotencyKeySchema,
  })
  .strict();
export const RequestLeaveTypeUpdateSchema = RequestLeaveTypeUpdateFieldsSchema.refine(
  ({ idempotency_key: _key, ...changes }) => Object.values(changes).some((value) => value !== undefined),
  { message: CHANGED_FIELD_MESSAGE },
);
export type RequestLeaveTypeUpdateFormValues = z.input<typeof RequestLeaveTypeUpdateSchema>;
export const toRequestLeaveTypeUpdate = (values: z.output<typeof RequestLeaveTypeUpdateSchema>) =>
  ({
    ...(values.name === undefined ? {} : { name: values.name }),
    ...(values.sort_order === undefined ? {} : { sort_order: values.sort_order }),
    ...(values.deducts === undefined ? {} : { deducts: values.deducts }),
    ...(values.paid === undefined ? {} : { paid: values.paid }),
    ...(values.document_rule === undefined ? {} : { document_rule: values.document_rule }),
    ...(values.count_basis === undefined ? {} : { count_basis: values.count_basis }),
    ...(values.allows_half_day === undefined ? {} : { allows_half_day: values.allows_half_day }),
    ...(values.excuses_attendance === undefined ? {} : { excuses_attendance: values.excuses_attendance }),
    ...(values.eligible_gender === undefined ? {} : { eligible_gender: values.eligible_gender }),
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestLeaveTypeUpdate">;

/** Activate and deactivate share one body. */
export const RequestLeaveTypeToggleSchema = z.object({ idempotency_key: LeaveIdempotencyKeySchema }).strict();
export const toRequestLeaveTypeToggle = (values: z.output<typeof RequestLeaveTypeToggleSchema>) =>
  ({ idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestLeaveTypeToggle">;
