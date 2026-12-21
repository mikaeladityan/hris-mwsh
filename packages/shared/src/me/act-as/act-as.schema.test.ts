import { expect, test } from "bun:test";
import {
  QueryActAsTargetSchema,
  RequestActAsSessionStartSchema,
  ResponseActAsSessionEndSchema,
  ResponseActAsSessionSchema,
  ResponseActAsStatusSchema,
  ResponseActAsTargetSchema,
} from "./act-as.schema.js";

const id = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const target = { id, email: "staff@example.com", name: "Budi Santoso" };
const startedAt = "2026-11-17T08:00:00.000Z";
const expiresAt = "2026-11-17T16:00:00.000Z";

test("status: a caller with no session passes", () => {
  expect(ResponseActAsStatusSchema.safeParse({ can_start: false, session: null }).success).toBe(true);
});

test("status: an active session passes", () => {
  const parsed = ResponseActAsStatusSchema.safeParse({
    can_start: true,
    session: { target, started_at: startedAt, expires_at: expiresAt },
  });
  expect(parsed.success).toBe(true);
});

test("status: can_start and session are required", () => {
  expect(ResponseActAsStatusSchema.safeParse({ session: null }).success).toBe(false);
  expect(ResponseActAsStatusSchema.safeParse({ can_start: true }).success).toBe(false);
  expect(ResponseActAsStatusSchema.safeParse({ can_start: "yes", session: null }).success).toBe(false);
});

test("target query: defaults are page 1 and take 25", () => {
  const parsed = QueryActAsTargetSchema.parse({});
  expect(parsed.page).toBe(1);
  expect(parsed.take).toBe(25);
  expect(parsed.search).toBeUndefined();
});

test("target query: string numbers from the URL pass", () => {
  const parsed = QueryActAsTargetSchema.parse({ search: "budi", page: "2", take: "100" });
  expect(parsed).toEqual({ search: "budi", page: 2, take: 100 });
});

test("target query: take outside 1 to 500 fails", () => {
  for (const take of [0, 501, "0", "501", -1, 1.5]) {
    expect(QueryActAsTargetSchema.safeParse({ take }).success, String(take)).toBe(false);
  }
});

test("target query: page below 1 fails", () => {
  for (const page of [0, "0", -1, 1.5]) {
    expect(QueryActAsTargetSchema.safeParse({ page }).success, String(page)).toBe(false);
  }
});

test("target row: a full row passes and every field is required", () => {
  const row = { ...target, role_name: "Staf", division_name: "Purchasing" };
  expect(ResponseActAsTargetSchema.safeParse(row).success).toBe(true);
  for (const key of Object.keys(row)) {
    const { [key as keyof typeof row]: _omitted, ...rest } = row;
    expect(ResponseActAsTargetSchema.safeParse(rest).success, key).toBe(false);
  }
});

test("start: a UUID target passes", () => {
  expect(RequestActAsSessionStartSchema.safeParse({ target_account_id: id }).success).toBe(true);
});

test("start: a bad or missing target id fails", () => {
  for (const target_account_id of ["not-a-uuid", "", 12, null]) {
    expect(RequestActAsSessionStartSchema.safeParse({ target_account_id }).success, String(target_account_id)).toBe(false);
  }
  expect(RequestActAsSessionStartSchema.safeParse({}).success).toBe(false);
});

test("start: an unknown key fails (strict)", () => {
  expect(RequestActAsSessionStartSchema.safeParse({ target_account_id: id, extra: 1 }).success).toBe(false);
});

const session = {
  tokens: { accessToken: "v3.local.abc", accessTokenExpiresIn: 900 },
  started_at: startedAt,
  expires_at: expiresAt,
  target,
};

test("session: start and resume response passes", () => {
  expect(ResponseActAsSessionSchema.safeParse(session).success).toBe(true);
});

test("session: accessTokenExpiresIn must be an integer", () => {
  const tokens = { accessToken: "v3.local.abc", accessTokenExpiresIn: 1.5 };
  expect(ResponseActAsSessionSchema.safeParse({ ...session, tokens }).success).toBe(false);
});

test("session: tokens and target are required", () => {
  const { tokens: _tokens, ...noTokens } = session;
  const { target: _target, ...noTarget } = session;
  expect(ResponseActAsSessionSchema.safeParse(noTokens).success).toBe(false);
  expect(ResponseActAsSessionSchema.safeParse(noTarget).success).toBe(false);
});

test("session end: ended is a boolean", () => {
  expect(ResponseActAsSessionEndSchema.safeParse({ ended: true }).success).toBe(true);
  expect(ResponseActAsSessionEndSchema.safeParse({ ended: false }).success).toBe(true);
  expect(ResponseActAsSessionEndSchema.safeParse({ ended: "true" }).success).toBe(false);
  expect(ResponseActAsSessionEndSchema.safeParse({}).success).toBe(false);
});

test("target query: search accepts 100 characters and refuses 101 (CODE branch r1 E)", () => {
  expect(QueryActAsTargetSchema.safeParse({ search: "a".repeat(100) }).success).toBe(true);
  const refused = QueryActAsTargetSchema.safeParse({ search: "a".repeat(101) });
  expect(refused.success).toBe(false);
  expect(refused.error?.issues[0]?.message).toBe("Pencarian maksimal 100 karakter");
});
