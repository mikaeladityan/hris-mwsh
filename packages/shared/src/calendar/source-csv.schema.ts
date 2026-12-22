import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";

// Form of the holiday CSV upload (docs/modules/calendar/api.md endpoint 18). The browser reads the file as text and
// the BFF sends it as `text/csv`. The size limit is 64 KiB in bytes (BR30). The API checks the columns and the rows;
// the form checks only that the file is not empty and not too large.
export const MAX_CALENDAR_CSV_BYTES = 65_536;

export const RequestCalendarSourceCsvFormSchema = z
  .object({
    csv_text: z
      .string({ message: "Berkas harus berupa teks" })
      .refine((text) => text.trim().length > 0, "Berkas CSV kosong")
      .refine((text) => new TextEncoder().encode(text).length <= MAX_CALENDAR_CSV_BYTES, "Berkas CSV maksimal 64 KB"),
  })
  .strict();
export type RequestCalendarSourceCsvFormValues = z.input<typeof RequestCalendarSourceCsvFormSchema>;

export const toRequestCalendarSourceCsv = (values: z.output<typeof RequestCalendarSourceCsvFormSchema>) =>
  values.csv_text satisfies ContractSchema<"RequestCalendarSourceCsv">;
