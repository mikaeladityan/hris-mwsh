import { z } from "zod";
import { BloodTypes, EmployeeStatuses, Genders, MaritalStatuses, Religions } from "../enums.js";
import type { ContractSchema } from "../lib/contract.js";
import {
  CHANGED_FIELD_MESSAGE,
  EmployeeDateSchema,
  EmployeeGuidSchema,
  EmployeeIdempotencyKeySchema,
  emptyToNull,
  hasChangedField,
  optionalText,
} from "./common.schema.js";

const FullNameSchema = z
  .string({ message: "Nama lengkap harus berupa teks" })
  .min(1, "Nama lengkap wajib diisi")
  .max(200, "Nama lengkap maksimal 200 karakter");
const EmailSchema = z
  .string({ message: "Email harus berupa teks" })
  .max(100, "Email maksimal 100 karakter")
  .email("Email tidak valid");
const GenderSchema = z.enum(Genders, { message: "Jenis kelamin tidak valid" });
// The Settings list `employee.required_fields` makes some of these required; the server answers 422 with the names.
const PreferredNameSchema = optionalText("Nama panggilan", 100);
const PhoneSchema = optionalText("Nomor telepon", 20);
const PersonalEmailSchema = z.union([z.literal(""), EmailSchema]);
const BirthDateSchema = z.union([z.literal(""), EmployeeDateSchema]);
// Personal columns of BR49. An empty select value is "" in the form and `null` on the wire.
const BirthPlaceSchema = optionalText("Tempat lahir", 100);
const ReligionSchema = z.union([z.literal(""), z.enum(Religions, { message: "Agama tidak valid" })]);
const MaritalStatusSchema = z.union([z.literal(""), z.enum(MaritalStatuses, { message: "Status pernikahan tidak valid" })]);
const BloodTypeSchema = z.union([z.literal(""), z.enum(BloodTypes, { message: "Golongan darah tidak valid" })]);
const GradeSchema = optionalText("Grade", 50);
const EmployeeClassSchema = optionalText("Kelas", 50);
const JobLevelSchema = optionalText("Level jabatan", 50);
// Sensitive columns (BR44): the API needs `employee:sensitive:read` for them. A NIK is 16 digits.
const NikSchema = z.union([z.literal(""), z.string({ message: "NIK harus berupa teks" }).regex(/^[0-9]{16}$/, "NIK harus 16 digit angka")]);
const AddressSchema = (label: string) => optionalText(label, 500);

const enumOrNull = <T extends string>(value: T | "" | undefined): T | null | undefined =>
  value === undefined ? undefined : value === "" ? null : value;

// ----- Create: one transaction writes the employee, the account, and the first primary assignment -----
// The employee number is not a field (BR3). `.strict()` makes an unknown key fail.
export const RequestEmployeeCreateSchema = z
  .object({
    company_id: EmployeeGuidSchema,
    full_name: FullNameSchema,
    preferred_name: PreferredNameSchema.optional(),
    birth_date: BirthDateSchema.optional(),
    gender: GenderSchema.optional(),
    phone: PhoneSchema.optional(),
    personal_email: PersonalEmailSchema.optional(),
    join_date: EmployeeDateSchema,
    // Optional (BR43): an empty select value or a missing key leaves the login email out of the body.
    email: PersonalEmailSchema.optional(),
    birth_place: BirthPlaceSchema.optional(),
    religion: ReligionSchema.optional(),
    marital_status: MaritalStatusSchema.optional(),
    blood_type: BloodTypeSchema.optional(),
    division_id: EmployeeGuidSchema,
    position_id: EmployeeGuidSchema,
    location_id: EmployeeGuidSchema,
    employee_type_id: EmployeeGuidSchema,
    work_arrangement_id: EmployeeGuidSchema,
    manager_id: EmployeeGuidSchema.optional(),
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();
export type RequestEmployeeCreateFormValues = z.input<typeof RequestEmployeeCreateSchema>;

export const toRequestEmployeeCreate = (values: z.output<typeof RequestEmployeeCreateSchema>) =>
  ({
    company_id: values.company_id,
    full_name: values.full_name,
    preferred_name: emptyToNull(values.preferred_name) ?? null,
    birth_date: emptyToNull(values.birth_date) ?? null,
    gender: values.gender ?? null,
    phone: emptyToNull(values.phone) ?? null,
    personal_email: emptyToNull(values.personal_email) ?? null,
    join_date: values.join_date,
    email: emptyToNull(values.email) ?? undefined,
    birth_place: emptyToNull(values.birth_place) ?? null,
    religion: enumOrNull(values.religion) ?? null,
    marital_status: enumOrNull(values.marital_status) ?? null,
    blood_type: enumOrNull(values.blood_type) ?? null,
    division_id: values.division_id,
    position_id: values.position_id,
    location_id: values.location_id,
    employee_type_id: values.employee_type_id,
    work_arrangement_id: values.work_arrangement_id,
    manager_id: values.manager_id ?? null,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestEmployeeCreate">;

// ----- Update: personal data only (BR21). A body has at least one field. -----
// Zod 4 forbids `.extend()` on a refined schema, so the base stays exported (FF02).
export const RequestEmployeeUpdateBaseSchema = z
  .object({
    full_name: FullNameSchema.optional(),
    preferred_name: PreferredNameSchema.optional(),
    birth_date: BirthDateSchema.optional(),
    gender: GenderSchema.optional(),
    phone: PhoneSchema.optional(),
    personal_email: PersonalEmailSchema.optional(),
    birth_place: BirthPlaceSchema.optional(),
    religion: ReligionSchema.optional(),
    marital_status: MaritalStatusSchema.optional(),
    blood_type: BloodTypeSchema.optional(),
    grade: GradeSchema.optional(),
    employee_class: EmployeeClassSchema.optional(),
    job_level: JobLevelSchema.optional(),
    nik: NikSchema.optional(),
    address_id_card: AddressSchema("Alamat KTP").optional(),
    address_residential: AddressSchema("Alamat domisili").optional(),
  })
  .strict();
export const RequestEmployeeUpdateSchema = RequestEmployeeUpdateBaseSchema.refine(hasChangedField, CHANGED_FIELD_MESSAGE);
export type RequestEmployeeUpdateFormValues = z.input<typeof RequestEmployeeUpdateSchema>;

export const toRequestEmployeeUpdate = (values: z.output<typeof RequestEmployeeUpdateSchema>) =>
  ({
    full_name: values.full_name,
    preferred_name: emptyToNull(values.preferred_name),
    birth_date: emptyToNull(values.birth_date),
    gender: values.gender,
    phone: emptyToNull(values.phone),
    personal_email: emptyToNull(values.personal_email),
    birth_place: emptyToNull(values.birth_place),
    religion: enumOrNull(values.religion),
    marital_status: enumOrNull(values.marital_status),
    blood_type: enumOrNull(values.blood_type),
    grade: emptyToNull(values.grade),
    employee_class: emptyToNull(values.employee_class),
    job_level: emptyToNull(values.job_level),
    nik: emptyToNull(values.nik),
    address_id_card: emptyToNull(values.address_id_card),
    address_residential: emptyToNull(values.address_residential),
  }) satisfies ContractSchema<"RequestEmployeeUpdate">;

// ----- Set the login email of a placeholder account (BR56) -----
export const RequestEmployeeAccountEmailSchema = z.object({ email: EmailSchema.min(1, "Email wajib diisi") }).strict();
export type RequestEmployeeAccountEmailFormValues = z.input<typeof RequestEmployeeAccountEmailSchema>;

export const toRequestEmployeeAccountEmail = (values: z.output<typeof RequestEmployeeAccountEmailSchema>) =>
  ({ email: values.email }) satisfies ContractSchema<"RequestEmployeeAccountEmail">;

// ----- Status change (BR5, BR6, BR12) -----
export const RequestEmployeeStatusChangeSchema = z
  .object({
    to_status: z.enum(EmployeeStatuses, { message: "Status tidak valid" }),
    reason_id: EmployeeGuidSchema,
    note: optionalText("Catatan", 500).optional(),
  })
  .strict();
export type RequestEmployeeStatusChangeFormValues = z.input<typeof RequestEmployeeStatusChangeSchema>;

export const toRequestEmployeeStatusChange = (values: z.output<typeof RequestEmployeeStatusChangeSchema>) =>
  ({
    to_status: values.to_status,
    reason_id: values.reason_id,
    note: emptyToNull(values.note) ?? null,
  }) satisfies ContractSchema<"RequestEmployeeStatusChange">;
