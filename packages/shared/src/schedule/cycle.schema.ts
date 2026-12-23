import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";
import { ScheduleDateSchema, ScheduleGuidSchema, ScheduleIdempotencyKeySchema, SchedulePeriodNoSchema, ScheduleRowVersionSchema } from "./common.schema.js";
import { ScheduleWorkModes } from "./roster.schema.js";

// The Siklus forms (BR52, AC112, AC129). A Siklus fills the weekly grid with N weeks of cells for its members.
// A day with no cell means "Ikut Pola Kerja". The upper bound of `day_no` (7 x weeks) and the Settings maximum of
// weeks are checked here with the bound of the contract (52) and again by the server.

export const ScheduleCycleMaxWeeks = 52;
export const ScheduleCycleMaxMembers = 500;
export const ScheduleCycleMaxCells = 12000;

const CycleNameSchema = z
  .string({ message: "Nama siklus harus berupa teks" })
  .min(1, "Nama siklus wajib diisi")
  .max(100, "Nama siklus maksimal 100 karakter");

const WeeksSchema = z
  .number({ message: "Jumlah minggu harus berupa angka" })
  .int("Jumlah minggu harus bilangan bulat")
  .min(1, "Jumlah minggu minimal 1")
  .max(ScheduleCycleMaxWeeks, "Jumlah minggu maksimal 52");

// ----- One cell -----
// Exactly one of a shift code, a day off, and a work mode (BR52). The area needs WFA (BR49).
export const ScheduleCycleCellBaseSchema = z
  .object({
    employee_id: ScheduleGuidSchema,
    day_no: z.number({ message: "Nomor hari harus berupa angka" }).int("Nomor hari tidak valid").min(1, "Nomor hari minimal 1").max(364, "Nomor hari maksimal 364"),
    // BR62: up to 3 periods for one day number. Absent means 1.
    period_no: SchedulePeriodNoSchema.optional(),
    shift_code: z.string().min(1, "Kode shift wajib diisi").max(20, "Kode shift maksimal 20 karakter").nullable(),
    is_day_off: z.boolean(),
    work_mode: z.enum(ScheduleWorkModes, { message: "Tempat Kerja tidak valid" }).nullable().optional(),
    wfa_area_id: ScheduleGuidSchema.nullable().optional(),
  })
  .strict();
export const ScheduleCycleCellSchema = ScheduleCycleCellBaseSchema.superRefine((value, ctx) => {
  const kinds = Number(value.shift_code !== null) + Number(value.is_day_off) + Number(Boolean(value.work_mode));
  if (kinds !== 1) ctx.addIssue({ code: "custom", path: ["shift_code"], message: "Pilih satu: shift, libur, atau Tempat Kerja" });
  if (value.wfa_area_id && value.work_mode !== "WFA") ctx.addIssue({ code: "custom", path: ["wfa_area_id"], message: "Area WFA hanya untuk Tempat Kerja WFA" });
  if (value.is_day_off && (value.period_no ?? 1) > 1) ctx.addIssue({ code: "custom", path: ["period_no"], message: "Libur berlaku untuk seluruh hari" });
});
export type ScheduleCycleCellFormValues = z.input<typeof ScheduleCycleCellSchema>;
export const toScheduleCycleCell = (values: z.output<typeof ScheduleCycleCellSchema>) =>
  ({
    employee_id: values.employee_id,
    day_no: values.day_no,
    ...(values.period_no && values.period_no > 1 ? { period_no: values.period_no } : {}),
    shift_code: values.shift_code,
    is_day_off: values.is_day_off,
    ...(values.work_mode ? { work_mode: values.work_mode, wfa_area_id: values.work_mode === "WFA" ? (values.wfa_area_id ?? null) : null } : {}),
  }) satisfies ContractSchema<"ScheduleCycleCell">;

// ----- The content shared by the create and the replace -----
// The form schema holds the fields the user edits and no key (the hook adds it at submit). The base stays unrefined
// for `.extend` (FF02); the refined schema is the resolver of the form.
const cycleContentFields = {
  name: CycleNameSchema,
  weeks: WeeksSchema,
  anchor_date: ScheduleDateSchema,
  members: z.array(ScheduleGuidSchema).min(1, "Pilih minimal satu anggota").max(ScheduleCycleMaxMembers, "Maksimal 500 anggota"),
  cells: z.array(ScheduleCycleCellSchema).max(ScheduleCycleMaxCells, "Maksimal 12000 sel"),
};

const cycleContentIssues = (
  value: { weeks: number; members: string[]; cells: { employee_id: string; day_no: number; period_no?: number; is_day_off: boolean }[] },
  ctx: z.RefinementCtx,
) => {
  const members = new Set(value.members);
  if (members.size !== value.members.length) ctx.addIssue({ code: "custom", path: ["members"], message: "Anggota tidak boleh dobel" });
  const seen = new Set<string>();
  const periods = new Map<string, { list: number[]; dayOff: number | null; first: number }>();
  value.cells.forEach((cell, index) => {
    if (!members.has(cell.employee_id)) ctx.addIssue({ code: "custom", path: ["cells", index, "employee_id"], message: "Sel milik pegawai yang bukan anggota" });
    if (cell.day_no > 7 * value.weeks) ctx.addIssue({ code: "custom", path: ["cells", index, "day_no"], message: "Nomor hari melebihi jumlah minggu siklus" });
    const period = cell.period_no ?? 1;
    const key = `${cell.employee_id}|${cell.day_no}|${period}`;
    if (seen.has(key)) ctx.addIssue({ code: "custom", path: ["cells", index], message: "Satu pegawai hanya boleh punya satu sel per hari dan periode" });
    seen.add(key);
    const dayKey = `${cell.employee_id}|${cell.day_no}`;
    const current = periods.get(dayKey) ?? { list: [], dayOff: null, first: index };
    current.list.push(period);
    if (cell.is_day_off) current.dayOff = index;
    periods.set(dayKey, current);
  });
  // BR62: the periods of one day are 1 to k with no gap, and a day off is the only cell of its day.
  for (const { list, dayOff, first } of periods.values()) {
    const sorted = [...list].sort((a, b) => a - b);
    if (!sorted.every((period, position) => period === position + 1)) ctx.addIssue({ code: "custom", path: ["cells", first], message: "Periode dalam satu hari harus berurutan mulai dari 1" });
    if (dayOff !== null && list.length > 1) ctx.addIssue({ code: "custom", path: ["cells", dayOff], message: "Libur tidak boleh bersama periode kerja" });
  }
};

export const ScheduleCycleFormBaseSchema = z.object({ location_id: ScheduleGuidSchema, ...cycleContentFields }).strict();
export const ScheduleCycleFormSchema = ScheduleCycleFormBaseSchema.superRefine(cycleContentIssues);
export type ScheduleCycleFormValues = z.input<typeof ScheduleCycleFormSchema>;

// ----- Create -----
export const RequestScheduleCycleCreateBaseSchema = ScheduleCycleFormBaseSchema.extend({
  idempotency_key: ScheduleIdempotencyKeySchema,
}).strict();
export const RequestScheduleCycleCreateSchema = RequestScheduleCycleCreateBaseSchema.superRefine(cycleContentIssues);
export type RequestScheduleCycleCreateFormValues = z.input<typeof RequestScheduleCycleCreateSchema>;
export const toRequestScheduleCycleCreate = (values: z.output<typeof RequestScheduleCycleCreateSchema>) =>
  ({
    idempotency_key: values.idempotency_key,
    location_id: values.location_id,
    name: values.name,
    weeks: values.weeks,
    anchor_date: values.anchor_date,
    members: values.members,
    cells: values.cells.map(toScheduleCycleCell),
  }) satisfies ContractSchema<"RequestScheduleCycleCreate">;

// ----- Replace (PUT) -----
// The location never changes, so it is not a field of the replace.
export const RequestScheduleCycleReplaceBaseSchema = z.object({ row_version: ScheduleRowVersionSchema, ...cycleContentFields }).strict();
export const RequestScheduleCycleReplaceSchema = RequestScheduleCycleReplaceBaseSchema.superRefine(cycleContentIssues);
export type RequestScheduleCycleReplaceFormValues = z.input<typeof RequestScheduleCycleReplaceSchema>;
export const toRequestScheduleCycleReplace = (values: z.output<typeof RequestScheduleCycleReplaceSchema>) =>
  ({
    row_version: values.row_version,
    name: values.name,
    weeks: values.weeks,
    anchor_date: values.anchor_date,
    members: values.members,
    cells: values.cells.map(toScheduleCycleCell),
  }) satisfies ContractSchema<"RequestScheduleCycleReplace">;

// ----- Activate or deactivate (PATCH) -----
export const RequestScheduleCycleUpdateSchema = z.object({ active: z.boolean({ message: "Status siklus tidak valid" }) }).strict();
export type RequestScheduleCycleUpdateFormValues = z.input<typeof RequestScheduleCycleUpdateSchema>;
export const toRequestScheduleCycleUpdate = (values: z.output<typeof RequestScheduleCycleUpdateSchema>) =>
  ({ active: values.active }) satisfies ContractSchema<"RequestScheduleCycleUpdate">;
