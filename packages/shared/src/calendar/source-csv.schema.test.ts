import { expect, test } from "bun:test";
import { MAX_CALENDAR_CSV_BYTES, RequestCalendarSourceCsvFormSchema, toRequestCalendarSourceCsv } from "./source-csv.schema.js";

const csv = "date,kind,name\n2027-03-11,NATIONAL_HOLIDAY,Nyepi\n";

test("source csv: a text file passes and is sent as the text itself", () => {
  expect(toRequestCalendarSourceCsv(RequestCalendarSourceCsvFormSchema.parse({ csv_text: csv }))).toBe(csv);
});

test("source csv: an empty file fails", () => {
  expect(RequestCalendarSourceCsvFormSchema.safeParse({ csv_text: "" }).success).toBe(false);
  expect(RequestCalendarSourceCsvFormSchema.safeParse({ csv_text: " \n " }).success).toBe(false);
});

test("source csv: the limit is 64 KiB in bytes, not in characters", () => {
  expect(RequestCalendarSourceCsvFormSchema.safeParse({ csv_text: "a".repeat(MAX_CALENDAR_CSV_BYTES) }).success).toBe(true);
  expect(RequestCalendarSourceCsvFormSchema.safeParse({ csv_text: "a".repeat(MAX_CALENDAR_CSV_BYTES + 1) }).success).toBe(false);
  expect(RequestCalendarSourceCsvFormSchema.safeParse({ csv_text: "é".repeat(MAX_CALENDAR_CSV_BYTES / 2 + 1) }).success).toBe(false);
});
