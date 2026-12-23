import { expect, test } from "bun:test";
import {
  RequestCalendarEntryImportBaseSchema,
  RequestCalendarEntryImportFormSchema,
  RequestCalendarImportExecuteSchema,
  toRequestCalendarImportExecute,
} from "./entry-import.schema.js";

const csv = () => new File(["COMPANY_CODE,DATE\nMDL,2027-05-14\n"], "hari.csv", { type: "text/csv" });
const id = "2f6f3b0e-8a7e-4c8e-9c53-6f3e5c1b9a10";

test("entry import form: a reason and a file pass", () => {
  const parsed = RequestCalendarEntryImportFormSchema.parse({ reason: "  Libur perusahaan 2027  ", file: csv() });
  expect(parsed.reason).toBe("Libur perusahaan 2027");
  expect(parsed.file.name).toBe("hari.csv");
});

test("entry import form: the reason has 1 to 500 characters after trim", () => {
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "", file: csv() }).success).toBe(false);
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "   ", file: csv() }).success).toBe(false);
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "a".repeat(500), file: csv() }).success).toBe(true);
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "a".repeat(501), file: csv() }).success).toBe(false);
});

test("entry import form: a missing or empty file fails, and the size cap is left to the Settings value", () => {
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "x" }).success).toBe(false);
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "x", file: new File([], "kosong.csv") }).success).toBe(false);
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "x", file: "hari.csv" }).success).toBe(false);
});

test("entry import form: the unrefined base can be extended (FF02, L397)", () => {
  const extended = RequestCalendarEntryImportBaseSchema.extend({ note: RequestCalendarEntryImportBaseSchema.shape.reason });
  expect(extended.safeParse({ reason: "x", file: csv(), note: "y" }).success).toBe(true);
});

test("entry import form: an unknown field fails", () => {
  expect(RequestCalendarEntryImportFormSchema.safeParse({ reason: "x", file: csv(), extra: 1 }).success).toBe(false);
});

test("import execute: the body is the import id and nothing else", () => {
  expect(toRequestCalendarImportExecute(RequestCalendarImportExecuteSchema.parse({ import_id: id }))).toEqual({ import_id: id });
  expect(RequestCalendarImportExecuteSchema.safeParse({ import_id: "bukan-uuid" }).success).toBe(false);
  expect(RequestCalendarImportExecuteSchema.safeParse({}).success).toBe(false);
  expect(RequestCalendarImportExecuteSchema.safeParse({ import_id: id, reason: "x" }).success).toBe(false);
});
