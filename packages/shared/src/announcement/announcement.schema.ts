import { z } from "zod";
import {
  CHANGED_FIELD_MESSAGE,
  EmployeeDateSchema,
  EmployeeGuidSchema,
  EmployeeIdempotencyKeySchema,
  emptyToNull,
  hasChangedField,
} from "../employee/common.schema.js";
import { AnnouncementAudienceModes } from "../enums.js";
import type { ContractSchema } from "../lib/contract.js";

// Form schemas of the Announcement module. They copy the bounds of
// packages/contract/openapi/components/announcement.yaml. Messages are Indonesian (FU08).
// The body is Markdown in the closed subset of BR28 (docs/modules/announcement/data.md → Text format).
// The form checks the length only. The server parses the subset at every save and answers 422 on `body`.

export const ANNOUNCEMENT_TITLE_MAX = 200;
export const ANNOUNCEMENT_BODY_MAX = 20000;
/** Ceiling of the list of listed employees (BR27). The Settings value is lower or equal. */
export const ANNOUNCEMENT_EMPLOYEE_IDS_MAX = 1000;

const TitleSchema = z
  .string({ message: "Judul harus berupa teks" })
  .min(1, "Judul wajib diisi")
  .max(ANNOUNCEMENT_TITLE_MAX, "Judul maksimal 200 karakter");
const BodySchema = z
  .string({ message: "Isi pengumuman harus berupa teks" })
  .min(1, "Isi pengumuman wajib diisi")
  .max(ANNOUNCEMENT_BODY_MAX, "Isi pengumuman maksimal 20.000 karakter");
/** An empty form value stays `""` and becomes `null` on the wire. */
const OptionalDateSchema = z.union([z.literal(""), EmployeeDateSchema]);
const OptionalDateTimeSchema = z.union([
  z.literal(""),
  z.iso.datetime({ offset: true, message: "Waktu tidak valid" }),
]);
const GuidListSchema = (max: number) =>
  z.array(EmployeeGuidSchema).max(max, `Maksimal ${max} pilihan`);

const AUDIENCE_MESSAGE = "Pilih satu mode audiens";

// ----- Create: the announcement, its audience, and the first version as a DRAFT (BR1, BR6) -----
// `.strict()` makes an unknown key fail. Every field is sent explicitly: the server never fills a Settings default.
// Zod 4 forbids `.extend()` on a refined schema, so the unrefined base stays exported (FF02).
export const RequestAnnouncementCreateBaseSchema = z
  .object({
    title: TitleSchema,
    body: BodySchema,
    ack_required: z.boolean({ message: "Pilihan konfirmasi baca tidak valid" }),
    due_date: OptionalDateSchema.optional(),
    display_ends_at: OptionalDateTimeSchema.optional(),
    audience_mode: z.enum(AnnouncementAudienceModes, { message: "Mode audiens tidak valid" }),
    all_companies: z.boolean({ message: "Pilihan semua perusahaan tidak valid" }).optional(),
    company_ids: GuidListSchema(100).optional(),
    employee_type_ids: GuidListSchema(100).optional(),
    division_ids: GuidListSchema(500).optional(),
    position_ids: GuidListSchema(500).optional(),
    location_ids: GuidListSchema(500).optional(),
    employee_ids: GuidListSchema(ANNOUNCEMENT_EMPLOYEE_IDS_MAX).optional(),
  })
  .strict();

type AudienceShape = {
  audience_mode?: (typeof AnnouncementAudienceModes)[number] | undefined;
  all_companies?: boolean | undefined;
  company_ids?: string[] | undefined;
  employee_type_ids?: string[] | undefined;
  division_ids?: string[] | undefined;
  position_ids?: string[] | undefined;
  location_ids?: string[] | undefined;
  employee_ids?: string[] | undefined;
};

const filled = (list: string[] | undefined): boolean => (list?.length ?? 0) > 0;

/** BR6: the two audience modes never mix; the mode `filters` needs a company or the choice of every company. */
const checkAudience = (value: AudienceShape, ctx: z.RefinementCtx): void => {
  if (value.audience_mode === undefined) return;
  const hasFilter =
    filled(value.employee_type_ids) || filled(value.division_ids) || filled(value.position_ids) || filled(value.location_ids);
  if (value.audience_mode === "employees") {
    if (!filled(value.employee_ids)) {
      ctx.addIssue({ code: "custom", path: ["employee_ids"], message: "Pilih minimal satu karyawan" });
    }
    if (value.all_companies === true || filled(value.company_ids) || hasFilter) {
      ctx.addIssue({ code: "custom", path: ["audience_mode"], message: AUDIENCE_MESSAGE });
    }
    return;
  }
  if (filled(value.employee_ids)) {
    ctx.addIssue({ code: "custom", path: ["employee_ids"], message: AUDIENCE_MESSAGE });
  }
  if (value.all_companies === true && filled(value.company_ids)) {
    ctx.addIssue({ code: "custom", path: ["company_ids"], message: "Semua perusahaan tidak bisa digabung dengan pilihan perusahaan" });
  }
};

/** BR1, BR22: a due date needs the flag "wajib konfirmasi baca". */
const checkDueDate = (
  value: { ack_required?: boolean | undefined; due_date?: string | undefined },
  ctx: z.RefinementCtx,
): void => {
  if (value.due_date !== undefined && value.due_date !== "" && value.ack_required !== true) {
    ctx.addIssue({ code: "custom", path: ["due_date"], message: "Tenggat hanya untuk pengumuman yang wajib dikonfirmasi" });
  }
};

export const RequestAnnouncementCreateSchema = RequestAnnouncementCreateBaseSchema.superRefine((value, ctx) => {
  checkDueDate(value, ctx);
  checkAudience(value, ctx);
  if (value.audience_mode === "filters" && value.all_companies !== true && !filled(value.company_ids)) {
    ctx.addIssue({ code: "custom", path: ["company_ids"], message: "Pilih minimal satu perusahaan atau semua perusahaan" });
  }
});
export type RequestAnnouncementCreateFormValues = z.input<typeof RequestAnnouncementCreateSchema>;

export const toRequestAnnouncementCreate = (values: z.output<typeof RequestAnnouncementCreateSchema>) =>
  ({
    title: values.title,
    body: values.body,
    ack_required: values.ack_required,
    due_date: emptyToNull(values.due_date) ?? null,
    display_ends_at: emptyToNull(values.display_ends_at) ?? null,
    audience_mode: values.audience_mode,
    all_companies: values.all_companies ?? false,
    company_ids: values.company_ids ?? [],
    employee_type_ids: values.employee_type_ids ?? [],
    division_ids: values.division_ids ?? [],
    position_ids: values.position_ids ?? [],
    location_ids: values.location_ids ?? [],
    employee_ids: values.employee_ids ?? [],
  }) satisfies ContractSchema<"RequestAnnouncementCreate">;

// ----- Update: a DRAFT version. A body has at least one field (`minProperties: 1`). -----
export const RequestAnnouncementUpdateBaseSchema = z
  .object({
    title: TitleSchema.optional(),
    body: BodySchema.optional(),
    ack_required: z.boolean({ message: "Pilihan konfirmasi baca tidak valid" }).optional(),
    due_date: OptionalDateSchema.optional(),
    display_ends_at: OptionalDateTimeSchema.optional(),
    audience_mode: z.enum(AnnouncementAudienceModes, { message: "Mode audiens tidak valid" }).optional(),
    all_companies: z.boolean({ message: "Pilihan semua perusahaan tidak valid" }).optional(),
    company_ids: GuidListSchema(100).optional(),
    employee_type_ids: GuidListSchema(100).optional(),
    division_ids: GuidListSchema(500).optional(),
    position_ids: GuidListSchema(500).optional(),
    location_ids: GuidListSchema(500).optional(),
    employee_ids: GuidListSchema(ANNOUNCEMENT_EMPLOYEE_IDS_MAX).optional(),
  })
  .strict();
export const RequestAnnouncementUpdateSchema = RequestAnnouncementUpdateBaseSchema.superRefine((value, ctx) => {
  if (!hasChangedField(value)) {
    ctx.addIssue({ code: "custom", path: [], message: CHANGED_FIELD_MESSAGE });
  }
  checkAudience(value, ctx);
});
export type RequestAnnouncementUpdateFormValues = z.input<typeof RequestAnnouncementUpdateSchema>;

export const toRequestAnnouncementUpdate = (values: z.output<typeof RequestAnnouncementUpdateSchema>) =>
  ({
    title: values.title,
    body: values.body,
    ack_required: values.ack_required,
    due_date: emptyToNull(values.due_date),
    display_ends_at: emptyToNull(values.display_ends_at),
    audience_mode: values.audience_mode,
    all_companies: values.all_companies,
    company_ids: values.company_ids,
    employee_type_ids: values.employee_type_ids,
    division_ids: values.division_ids,
    position_ids: values.position_ids,
    location_ids: values.location_ids,
    employee_ids: values.employee_ids,
  }) satisfies ContractSchema<"RequestAnnouncementUpdate">;

// ----- Schedule: the dialog holds the time; the hook sets the key (S11, FS10) -----
export const RequestAnnouncementScheduleSchema = z
  .object({
    publish_at: z.iso.datetime({ offset: true, message: "Waktu terbit tidak valid" }),
    idempotency_key: EmployeeIdempotencyKeySchema,
  })
  .strict();
export type RequestAnnouncementScheduleFormValues = z.input<typeof RequestAnnouncementScheduleSchema>;

export const toRequestAnnouncementSchedule = (values: z.output<typeof RequestAnnouncementScheduleSchema>) =>
  ({
    publish_at: values.publish_at,
    idempotency_key: values.idempotency_key,
  }) satisfies ContractSchema<"RequestAnnouncementSchedule">;

// ----- Publish, expire, and archive carry the key only -----
export const RequestAnnouncementPublishSchema = z.object({ idempotency_key: EmployeeIdempotencyKeySchema }).strict();
export const RequestAnnouncementExpireSchema = z.object({ idempotency_key: EmployeeIdempotencyKeySchema }).strict();
export const RequestAnnouncementArchiveSchema = z.object({ idempotency_key: EmployeeIdempotencyKeySchema }).strict();

export const toRequestAnnouncementPublish = (values: z.output<typeof RequestAnnouncementPublishSchema>) =>
  ({ idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestAnnouncementPublish">;
export const toRequestAnnouncementExpire = (values: z.output<typeof RequestAnnouncementExpireSchema>) =>
  ({ idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestAnnouncementExpire">;
export const toRequestAnnouncementArchive = (values: z.output<typeof RequestAnnouncementArchiveSchema>) =>
  ({ idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestAnnouncementArchive">;

// ----- Acknowledge: the version and its hash, never an employee id (BR17, AC30) -----
export const RequestAnnouncementAcknowledgeSchema = z
  .object({
    version_id: EmployeeGuidSchema,
    content_hash: z
      .string({ message: "Hash isi harus berupa teks" })
      .regex(/^[0-9a-f]{64}$/, "Hash isi tidak valid"),
  })
  .strict();
export type RequestAnnouncementAcknowledgeFormValues = z.input<typeof RequestAnnouncementAcknowledgeSchema>;

export const toRequestAnnouncementAcknowledge = (values: z.output<typeof RequestAnnouncementAcknowledgeSchema>) =>
  ({
    version_id: values.version_id,
    content_hash: values.content_hash,
  }) satisfies ContractSchema<"RequestAnnouncementAcknowledge">;
