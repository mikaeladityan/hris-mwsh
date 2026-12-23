import { z } from "zod";
import { EmployeeGuidSchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";

// Forms of the entry import (docs/modules/calendar/api.md endpoints 22 and 23, ui.md `/calendar/changes/import`).
// The upload form holds the file and the reason. The wire body is multipart, so the BFF builds it from these two
// values; the wire `reason` is `ContractSchema<"RequestCalendarEntryImportPreview">["reason"]`.
// The size and the row caps are Settings values (BR45) that the screen reads from the config, so this schema
// checks only that a file exists and is not empty. The API checks the header, the rows, and the caps.

// Zod 4 forbids `.extend()` on a refined schema, so the refined schema keeps its unrefined base exported (FF02, L397).
export const RequestCalendarEntryImportBaseSchema = z
  .object({
    reason: z
      .string({ message: "Alasan harus berupa teks" })
      .trim()
      .min(1, "Alasan wajib diisi")
      .max(500, "Alasan maksimal 500 karakter"),
    file: z.custom<File>((value) => value instanceof File, { message: "Pilih berkas CSV" }),
  })
  .strict();

export const RequestCalendarEntryImportFormSchema = RequestCalendarEntryImportBaseSchema.superRefine((values, ctx) => {
  if (values.file.size === 0) {
    ctx.addIssue({ code: "custom", path: ["file"], message: "Berkas CSV kosong" });
  }
});
export type RequestCalendarEntryImportFormValues = z.input<typeof RequestCalendarEntryImportFormSchema>;

export const toRequestCalendarEntryImportReason = (values: z.output<typeof RequestCalendarEntryImportFormSchema>) =>
  values.reason satisfies ContractSchema<"RequestCalendarEntryImportPreview">["reason"];

// Body of the execute of both imports (endpoints 23 and 27): the import id and no other field.
export const RequestCalendarImportExecuteSchema = z
  .object({
    import_id: EmployeeGuidSchema,
  })
  .strict();
export type RequestCalendarImportExecuteValues = z.input<typeof RequestCalendarImportExecuteSchema>;

export const toRequestCalendarImportExecute = (values: z.output<typeof RequestCalendarImportExecuteSchema>) =>
  ({ import_id: values.import_id }) satisfies ContractSchema<"RequestCalendarImportExecute">;
