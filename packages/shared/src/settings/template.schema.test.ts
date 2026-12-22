import { expect, test } from "bun:test";
import { RequestSettingsTemplateVersionSchema, toRequestSettingsTemplateVersion } from "./template.schema.js";

const body = {
  title: "Perubahan diajukan",
  body: "{maker_name} mengajukan perubahan.",
  effective_from: "2027-02-01",
  reason: "Perbarui teks",
  idempotency_key: "3f2504e0-4f89-41d3-9a0c-0305e82c3301",
};

test("template version: a valid body passes and the converter returns it", () => {
  const parsed = RequestSettingsTemplateVersionSchema.parse(body);
  expect(toRequestSettingsTemplateVersion(parsed)).toEqual(body);
});

test("template version: the title runs from 1 to 200 characters", () => {
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, title: "" }).success).toBe(false);
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, title: "a".repeat(200) }).success).toBe(true);
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, title: "a".repeat(201) }).success).toBe(false);
});

test("template version: the body runs from 1 to 2000 characters", () => {
  const empty = RequestSettingsTemplateVersionSchema.safeParse({ ...body, body: "" });
  expect(empty.success).toBe(false);
  if (!empty.success) expect(empty.error.issues[0]?.path).toEqual(["body"]);
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, body: "a".repeat(2000) }).success).toBe(true);
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, body: "a".repeat(2001) }).success).toBe(false);
});

test("template version: the browser does not check placeholders (the server does, BR24)", () => {
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, body: "{salary}" }).success).toBe(true);
});

test("template version: a missing reason or a bad date fails", () => {
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, reason: "" }).success).toBe(false);
  expect(RequestSettingsTemplateVersionSchema.safeParse({ ...body, effective_from: "2027-02-31" }).success).toBe(false);
});
