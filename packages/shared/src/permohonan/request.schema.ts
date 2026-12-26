import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import {
  PermohonanAttendanceKindSchema,
  PermohonanDateSchema,
  PermohonanDayChangeKindSchema,
  PermohonanDayPartSchema,
  PermohonanGuidSchema,
  PermohonanIdempotencyKeySchema,
  PermohonanInstantSchema,
  PermohonanKindSchema,
  PermohonanOnBehalfReasonSchema,
  PermohonanReasonSchema,
  PermohonanTimeSchema,
  refineByKind,
} from "./common.schema.js";

// Forms of the employee and of HR for a request (docs/modules/permohonan/api.md → POST /me/requests/preview,
// POST /me/requests, POST /requests/preview, POST /requests). The files of the multipart body are not in the schema:
// the form holds them apart (at most 3). The checks that need data (limits, balance, backdate, overlap) stay in the
// API. `...FieldsSchema` is the unrefined base: `.pick`, `.omit`, `.extend`, and `.partial` throw on a refined
// schema (L397, FF02). The refined schema adds the per-kind checks of `refineByKind`.

const KindFields = {
  leave_type_id: PermohonanGuidSchema.optional(),
  start_date: PermohonanDateSchema.optional(),
  end_date: PermohonanDateSchema.optional(),
  day_part: PermohonanDayPartSchema.optional(),
  work_date: PermohonanDateSchema.optional(),
  change_kind: PermohonanDayChangeKindSchema.optional(),
  custom_start: PermohonanTimeSchema.optional(),
  custom_end: PermohonanTimeSchema.optional(),
  attendance_kind: PermohonanAttendanceKindSchema.optional(),
  proposed_in: PermohonanInstantSchema.optional(),
  proposed_out: PermohonanInstantSchema.optional(),
  reason: PermohonanReasonSchema.optional(),
};

export const RequestPermohonanPreviewFieldsSchema = z.object({ kind: PermohonanKindSchema, ...KindFields }).strict();
export const RequestPermohonanPreviewSchema = RequestPermohonanPreviewFieldsSchema.superRefine(refineByKind);
export type RequestPermohonanPreviewFormValues = z.input<typeof RequestPermohonanPreviewSchema>;

export const RequestPermohonanCreateFieldsSchema = z
  .object({
    kind: PermohonanKindSchema,
    ...KindFields,
    previous_request_id: PermohonanGuidSchema.optional(),
    idempotency_key: PermohonanIdempotencyKeySchema,
  })
  .strict();
export const RequestPermohonanCreateSchema = RequestPermohonanCreateFieldsSchema.superRefine(refineByKind);
export type RequestPermohonanCreateFormValues = z.input<typeof RequestPermohonanCreateSchema>;

export const RequestPermohonanPreviewOnBehalfFieldsSchema = RequestPermohonanPreviewFieldsSchema.extend({
  employee_id: PermohonanGuidSchema,
});
export const RequestPermohonanPreviewOnBehalfSchema = RequestPermohonanPreviewOnBehalfFieldsSchema.superRefine(refineByKind);
export type RequestPermohonanPreviewOnBehalfFormValues = z.input<typeof RequestPermohonanPreviewOnBehalfSchema>;

export const RequestPermohonanCreateOnBehalfFieldsSchema = RequestPermohonanCreateFieldsSchema.extend({
  employee_id: PermohonanGuidSchema,
  on_behalf_reason: PermohonanOnBehalfReasonSchema,
});
export const RequestPermohonanCreateOnBehalfSchema = RequestPermohonanCreateOnBehalfFieldsSchema.superRefine(refineByKind);
export type RequestPermohonanCreateOnBehalfFormValues = z.input<typeof RequestPermohonanCreateOnBehalfSchema>;

/** Keeps the keys that hold a value: an empty optional field is a missing key on the wire. */
const present = <T extends object>(values: T): { [K in keyof T]?: Exclude<T[K], undefined> } =>
  Object.fromEntries(Object.entries(values).filter(([, value]) => value !== undefined)) as { [K in keyof T]?: Exclude<T[K], undefined> };

const kindFields = (values: z.output<typeof RequestPermohonanPreviewSchema>) =>
  present({
    leave_type_id: values.leave_type_id,
    start_date: values.start_date,
    end_date: values.end_date,
    day_part: values.day_part,
    work_date: values.work_date,
    change_kind: values.change_kind,
    custom_start: values.custom_start,
    custom_end: values.custom_end,
    attendance_kind: values.attendance_kind,
    proposed_in: values.proposed_in,
    proposed_out: values.proposed_out,
    reason: values.reason,
  });

export const toRequestPermohonanPreview = (values: z.output<typeof RequestPermohonanPreviewSchema>) =>
  ({ kind: values.kind, ...kindFields(values) }) satisfies ContractSchema<"RequestPermohonanPreview">;

export const toRequestPermohonanCreate = (values: z.output<typeof RequestPermohonanCreateSchema>) =>
  ({
    kind: values.kind,
    idempotency_key: values.idempotency_key,
    ...present({ previous_request_id: values.previous_request_id }),
    ...kindFields(values),
  }) satisfies ContractSchema<"RequestPermohonanCreate">;

export const toRequestPermohonanPreviewOnBehalf = (values: z.output<typeof RequestPermohonanPreviewOnBehalfSchema>) =>
  ({ employee_id: values.employee_id, kind: values.kind, ...kindFields(values) }) satisfies ContractSchema<"RequestPermohonanPreviewOnBehalf">;

export const toRequestPermohonanCreateOnBehalf = (values: z.output<typeof RequestPermohonanCreateOnBehalfSchema>) =>
  ({
    employee_id: values.employee_id,
    on_behalf_reason: values.on_behalf_reason,
    kind: values.kind,
    idempotency_key: values.idempotency_key,
    ...present({ previous_request_id: values.previous_request_id }),
    ...kindFields(values),
  }) satisfies ContractSchema<"RequestPermohonanCreateOnBehalf">;
