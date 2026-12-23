import { expect, test } from "bun:test";
import {
  QueryPrivacyNoticeVersionSchema,
  RequestPrivacyNoticeVersionCreateSchema,
  RequestPrivacyNoticeVersionUpdateSchema,
  toPrivacyNoticeVersionQuery,
  toRequestPrivacyNoticeVersionCreate,
  toRequestPrivacyNoticeVersionUpdate,
} from "./version.schema.js";

const id = "aaaaaaaa-0000-0000-0000-000000000002";
const body = { title: "Pemberitahuan Privasi", body: "Isi pemberitahuan.", company_ids: [id], employee_type_ids: [], category_ids: [id] };

test("version create: the required fields pass and the title is trimmed", () => {
  expect(toRequestPrivacyNoticeVersionCreate(RequestPrivacyNoticeVersionCreateSchema.parse({ ...body, title: "  Judul  " }))).toEqual({
    ...body,
    title: "Judul",
  });
});

test("version create: title 1 to 200, body 1 to 20,000 with no NUL byte, at least one company", () => {
  const parse = (patch: object) => RequestPrivacyNoticeVersionCreateSchema.safeParse({ ...body, ...patch }).success;
  expect(parse({ title: "   " })).toBe(false);
  expect(parse({ title: "a".repeat(201) })).toBe(false);
  expect(parse({ body: "" })).toBe(false);
  expect(parse({ body: "a".repeat(20_000) })).toBe(true);
  expect(parse({ body: "a".repeat(20_001) })).toBe(false);
  expect(parse({ body: "isi\u0000rahasia" })).toBe(false);
  expect(parse({ company_ids: [] })).toBe(false);
  expect(parse({ company_ids: ["x"] })).toBe(false);
});

test("version update: at least one field, and a key outside the contract fails", () => {
  expect(RequestPrivacyNoticeVersionUpdateSchema.safeParse({}).success).toBe(false);
  expect(RequestPrivacyNoticeVersionUpdateSchema.safeParse({ status: "PUBLISHED" }).success).toBe(false);
  expect(toRequestPrivacyNoticeVersionUpdate(RequestPrivacyNoticeVersionUpdateSchema.parse({ category_ids: [] }))).toEqual({ category_ids: [] });
});

test("version list query: scope, status, and company filters; the list window holds", () => {
  expect(QueryPrivacyNoticeVersionSchema.parse({ scope: "waiting_me", status: "DRAFT", search: " privasi " })).toEqual({
    scope: "waiting_me",
    status: "DRAFT",
    search: "privasi",
    page: 1,
    take: 25,
  });
  expect(QueryPrivacyNoticeVersionSchema.safeParse({ status: "OLD" }).success).toBe(false);
  expect(QueryPrivacyNoticeVersionSchema.safeParse({ page: "500", take: "25" }).success).toBe(false);
  expect(toPrivacyNoticeVersionQuery(QueryPrivacyNoticeVersionSchema.parse({ search: "" })).search).toBeUndefined();
});
