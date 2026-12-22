import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";
import {
  CHANGED_FIELD_MESSAGE,
  hasChangedField,
  SettingsCodeSchema,
  SettingsGuidSchema,
  SettingsIdempotencyKeySchema,
  SettingsNameSchema,
} from "./common.schema.js";

const TimeZoneSchema = z
  .string({ message: "Zona waktu harus berupa teks" })
  .min(1, "Zona waktu wajib dipilih")
  .max(64, "Zona waktu maksimal 64 karakter")
  .regex(/^[A-Za-z_]+(\/[A-Za-z0-9_+-]+)+$/, "Zona waktu tidak valid");

const SortOrderSchema = z
  .number({ message: "Urutan harus berupa angka" })
  .int("Urutan harus bilangan bulat")
  .min(0, "Urutan minimal 0")
  .max(9999, "Urutan maksimal 9999");

// ----- Company: the panel of master data -----
export const RequestSettingsCompanyCreateSchema = z
  .object({
    code: SettingsCodeSchema,
    legal_name: SettingsNameSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestSettingsCompanyCreateFormValues = z.input<typeof RequestSettingsCompanyCreateSchema>;

export const toRequestSettingsCompanyCreate = (values: z.output<typeof RequestSettingsCompanyCreateSchema>) =>
  ({
    code: values.code,
    legal_name: values.legal_name,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsCompanyCreate">;

// The code never changes after create. A PATCH body has at least one field. Zod 4 forbids `.extend()` on a
// refined schema, so the base stays exported (L397).
export const RequestSettingsCompanyUpdateBaseSchema = z
  .object({
    legal_name: SettingsNameSchema.optional(),
    active: z.boolean({ message: "Status harus berupa ya atau tidak" }).optional(),
  })
  .strict();
export const RequestSettingsCompanyUpdateSchema = RequestSettingsCompanyUpdateBaseSchema.refine(hasChangedField, CHANGED_FIELD_MESSAGE);
export type RequestSettingsCompanyUpdateFormValues = z.input<typeof RequestSettingsCompanyUpdateSchema>;

export const toRequestSettingsCompanyUpdate = (values: z.output<typeof RequestSettingsCompanyUpdateSchema>) =>
  ({ legal_name: values.legal_name, active: values.active }) satisfies ContractSchema<"RequestSettingsCompanyUpdate">;

// ----- Location -----
export const RequestSettingsLocationCreateSchema = z
  .object({
    company_id: SettingsGuidSchema,
    code: SettingsCodeSchema,
    name: SettingsNameSchema,
    location_type_id: SettingsGuidSchema,
    time_zone: TimeZoneSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestSettingsLocationCreateFormValues = z.input<typeof RequestSettingsLocationCreateSchema>;

export const toRequestSettingsLocationCreate = (values: z.output<typeof RequestSettingsLocationCreateSchema>) =>
  ({
    company_id: values.company_id,
    code: values.code,
    name: values.name,
    location_type_id: values.location_type_id,
    time_zone: values.time_zone,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsLocationCreate">;

export const RequestSettingsLocationUpdateBaseSchema = z
  .object({
    name: SettingsNameSchema.optional(),
    location_type_id: SettingsGuidSchema.optional(),
    time_zone: TimeZoneSchema.optional(),
    active: z.boolean({ message: "Status harus berupa ya atau tidak" }).optional(),
  })
  .strict();
export const RequestSettingsLocationUpdateSchema = RequestSettingsLocationUpdateBaseSchema.refine(hasChangedField, CHANGED_FIELD_MESSAGE);
export type RequestSettingsLocationUpdateFormValues = z.input<typeof RequestSettingsLocationUpdateSchema>;

export const toRequestSettingsLocationUpdate = (values: z.output<typeof RequestSettingsLocationUpdateSchema>) =>
  ({
    name: values.name,
    location_type_id: values.location_type_id,
    time_zone: values.time_zone,
    active: values.active,
  }) satisfies ContractSchema<"RequestSettingsLocationUpdate">;

// ----- Reference list item -----
export const RequestSettingsReferenceItemCreateSchema = z
  .object({
    code: SettingsCodeSchema,
    name: SettingsNameSchema,
    sort_order: SortOrderSchema,
    idempotency_key: SettingsIdempotencyKeySchema,
  })
  .strict();
export type RequestSettingsReferenceItemCreateFormValues = z.input<typeof RequestSettingsReferenceItemCreateSchema>;

export const toRequestSettingsReferenceItemCreate = (values: z.output<typeof RequestSettingsReferenceItemCreateSchema>) =>
  ({
    code: values.code,
    name: values.name,
    sort_order: values.sort_order,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestSettingsReferenceItemCreate">;

export const RequestSettingsReferenceItemUpdateBaseSchema = z
  .object({
    name: SettingsNameSchema.optional(),
    sort_order: SortOrderSchema.optional(),
    active: z.boolean({ message: "Status harus berupa ya atau tidak" }).optional(),
  })
  .strict();
export const RequestSettingsReferenceItemUpdateSchema = RequestSettingsReferenceItemUpdateBaseSchema.refine(
  hasChangedField,
  CHANGED_FIELD_MESSAGE,
);
export type RequestSettingsReferenceItemUpdateFormValues = z.input<typeof RequestSettingsReferenceItemUpdateSchema>;

export const toRequestSettingsReferenceItemUpdate = (values: z.output<typeof RequestSettingsReferenceItemUpdateSchema>) =>
  ({
    name: values.name,
    sort_order: values.sort_order,
    active: values.active,
  }) satisfies ContractSchema<"RequestSettingsReferenceItemUpdate">;
