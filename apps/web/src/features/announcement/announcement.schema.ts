import { z } from "zod";
import { EmployeeDateSchema } from "@hris/shared/employee/common.schema";
import {
  RequestAnnouncementCreateBaseSchema,
  RequestAnnouncementCreateSchema,
  toRequestAnnouncementCreate,
} from "@hris/shared/announcement/announcement.schema";
import type {
  RequestAnnouncementCreateDTO,
  RequestAnnouncementUpdateDTO,
  ResponseAnnouncementDTO,
  ResponseAnnouncementVersionDTO,
} from "@/lib/contract-types";

// The create and edit form (announcement/ui.md). The wire body holds `display_ends_at` as a date and time; the form asks
// for a day ("Tampil sampai") and the converter sets the end of that day in the business time zone (Asia/Jakarta, WIB).
// Every other rule comes from the shared schema, so the two checks never drift (FF02).

const BUSINESS_TIME_ZONE = "Asia/Jakarta";
/** WIB has no daylight saving: a fixed offset is exact. */
const BUSINESS_OFFSET = "+07:00";

const OptionalDaySchema = z.union([z.literal(""), EmployeeDateSchema]);

const AnnouncementFormBaseSchema = RequestAnnouncementCreateBaseSchema.omit({ display_ends_at: true }).extend({
  display_ends_on: OptionalDaySchema.optional(),
});

type FormInput = z.input<typeof AnnouncementFormBaseSchema>;

/** The end of a business day as a wire date and time, or null for no date. */
export const toDisplayEndsAt = (day: string | undefined): string | null =>
  day === undefined || day === "" ? null : `${day}T23:59:59${BUSINESS_OFFSET}`;

const businessDay = (instant: Date): string =>
  new Intl.DateTimeFormat("en-CA", { timeZone: BUSINESS_TIME_ZONE, year: "numeric", month: "2-digit", day: "2-digit" }).format(instant);

/** The day shown as the default of "Tampil sampai": today in WIB plus the Settings `default_display_days` (AC21). */
export function defaultDisplayEndsOn(days: number, now: Date): string {
  const start = new Date(`${businessDay(now)}T00:00:00Z`);
  start.setUTCDate(start.getUTCDate() + days);
  return start.toISOString().slice(0, 10);
}

const toSharedInput = ({ display_ends_on, ...rest }: FormInput) => ({ ...rest, display_ends_at: toDisplayEndsAt(display_ends_on) ?? "" });

export const AnnouncementFormSchema = AnnouncementFormBaseSchema.superRefine((value, ctx) => {
  // The shared schema owns the cross-field rules (BR6, BR22). Its own limits already ran on the base, so only its
  // rule issues are forwarded: each message shows once.
  const shared = RequestAnnouncementCreateSchema.safeParse(toSharedInput(value));
  if (shared.success) return;
  for (const issue of shared.error.issues) {
    if (issue.code === "custom") ctx.addIssue({ code: "custom", path: issue.path, message: issue.message });
  }
});
export type AnnouncementFormValues = z.input<typeof AnnouncementFormSchema>;

/** The create body. It sends every value explicitly: the server never fills a default (api.md, `RequestAnnouncementCreate`). */
export const toAnnouncementCreateRequest = (values: AnnouncementFormValues): RequestAnnouncementCreateDTO =>
  toRequestAnnouncementCreate(RequestAnnouncementCreateSchema.parse(toSharedInput(values)));

/** The edit body of a DRAFT. After the first publish the audience is fixed (BR10), so the body leaves it out. */
export function toAnnouncementUpdateRequest(
  values: AnnouncementFormValues,
  options: { audienceLocked: boolean },
): RequestAnnouncementUpdateDTO {
  const { title, body, ack_required, due_date, display_ends_at, ...audience } = toAnnouncementCreateRequest(values);
  const text = { title, body, ack_required, due_date, display_ends_at };
  return options.audienceLocked ? text : { ...text, ...audience };
}

/** Form values of an edit page: the shown version and the stored audience. */
export function toAnnouncementFormValues(detail: ResponseAnnouncementDTO, version: ResponseAnnouncementVersionDTO): AnnouncementFormValues {
  const audience = detail.audience;
  return {
    title: version.title,
    body: version.body,
    ack_required: version.ack_required,
    due_date: version.due_date ?? "",
    display_ends_on: version.display_ends_at ? businessDay(new Date(version.display_ends_at)) : "",
    audience_mode: audience.audience_mode,
    all_companies: audience.all_companies,
    company_ids: audience.companies.map((item) => item.id),
    employee_type_ids: audience.employee_types.map((item) => item.id),
    division_ids: audience.divisions.map((item) => item.id),
    position_ids: audience.positions.map((item) => item.id),
    location_ids: audience.locations.map((item) => item.id),
    employee_ids: audience.employees.map((item) => item.id),
  };
}

// ----- The publish dialog: "Terbitkan sekarang" or "Jadwalkan" (announcement/ui.md → Publish dialog) -----
const OptionalTimeSchema = z.union([z.literal(""), z.string().regex(/^([01]\d|2[0-3]):[0-5]\d$/, "Jam tidak valid")]);

export const PublishFormSchema = z
  .object({
    mode: z.enum(["now", "schedule"]),
    publish_date: OptionalDaySchema.optional(),
    publish_time: OptionalTimeSchema.optional(),
  })
  .superRefine((value, ctx) => {
    if (value.mode !== "schedule") return;
    if (!value.publish_date) ctx.addIssue({ code: "custom", path: ["publish_date"], message: "Tanggal terbit wajib diisi" });
    if (!value.publish_time) ctx.addIssue({ code: "custom", path: ["publish_time"], message: "Jam terbit wajib diisi" });
    if (value.publish_date && value.publish_time && Date.parse(toSchedulePublishAt(value)) <= Date.now()) {
      ctx.addIssue({ code: "custom", path: ["publish_date"], message: "Waktu terbit harus di masa depan" });
    }
  });
export type PublishFormValues = z.input<typeof PublishFormSchema>;

/** The wire time of a schedule: the typed day and time in the business time zone (WIB). */
export const toSchedulePublishAt = (values: Pick<PublishFormValues, "publish_date" | "publish_time">): string =>
  `${values.publish_date}T${values.publish_time}:00${BUSINESS_OFFSET}`;
