import { describe, expect, test } from "bun:test";
import { AnnouncementAudienceModes, AnnouncementVersionStatuses } from "../enums.ts";
import {
  QueryAnnouncementDetailSchema,
  QueryAnnouncementSchema,
  toAnnouncementQuery,
  toRecipientsQuery,
} from "./announcement-query.schema.ts";
import {
  RequestAnnouncementAcknowledgeSchema,
  RequestAnnouncementCreateBaseSchema,
  RequestAnnouncementCreateSchema,
  RequestAnnouncementScheduleSchema,
  RequestAnnouncementUpdateBaseSchema,
  RequestAnnouncementUpdateSchema,
  toRequestAnnouncementAcknowledge,
  toRequestAnnouncementCreate,
  toRequestAnnouncementUpdate,
} from "./announcement.schema.ts";

const COMPANY = "11111111-1111-4111-8111-111111111111";
const EMPLOYEE = "22222222-2222-4222-8222-222222222222";
const VERSION = "33333333-3333-4333-8333-333333333333";
const KEY = "44444444-4444-4444-8444-444444444444";
const HASH = "a".repeat(64);

const createBody = {
  title: "Aturan seragam baru",
  body: "Mulai **Senin** ikuti aturan baru.",
  ack_required: true,
  audience_mode: "filters" as const,
  company_ids: [COMPANY],
};

describe("enums follow the contract", () => {
  test("the lists hold the database values", () => {
    expect([...AnnouncementVersionStatuses]).toEqual(["DRAFT", "SCHEDULED", "PUBLISHED", "SUPERSEDED", "EXPIRED", "ARCHIVED"]);
    expect([...AnnouncementAudienceModes]).toEqual(["filters", "employees"]);
  });
});

describe("RequestAnnouncementCreateSchema", () => {
  test("a valid body maps to the wire request with explicit empty values", () => {
    const body = toRequestAnnouncementCreate(RequestAnnouncementCreateSchema.parse(createBody));
    expect(body).toEqual({
      title: "Aturan seragam baru",
      body: "Mulai **Senin** ikuti aturan baru.",
      ack_required: true,
      due_date: null,
      display_ends_at: null,
      audience_mode: "filters",
      all_companies: false,
      company_ids: [COMPANY],
      employee_type_ids: [],
      division_ids: [],
      position_ids: [],
      location_ids: [],
      employee_ids: [],
    });
  });

  test("an empty title, a title over 200, and a body over 20,000 fail with the field path", () => {
    const empty = RequestAnnouncementCreateSchema.safeParse({ ...createBody, title: "" });
    expect(empty.success).toBe(false);
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, title: "a".repeat(201) }).success).toBe(false);
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, title: "a".repeat(200) }).success).toBe(true);
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, body: "a".repeat(20001) }).success).toBe(false);
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, body: "a".repeat(20000) }).success).toBe(true);
    if (!empty.success) expect(empty.error.issues[0]?.path).toEqual(["title"]);
  });

  test("a due date needs the flag", () => {
    const result = RequestAnnouncementCreateSchema.safeParse({ ...createBody, ack_required: false, due_date: "2027-03-15" });
    expect(result.success).toBe(false);
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, due_date: "2027-03-15" }).success).toBe(true);
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, ack_required: false, due_date: "" }).success).toBe(true);
  });

  test("the two audience modes never mix (BR6)", () => {
    expect(
      RequestAnnouncementCreateSchema.safeParse({ ...createBody, employee_ids: [EMPLOYEE] }).success,
    ).toBe(false);
    expect(
      RequestAnnouncementCreateSchema.safeParse({ ...createBody, audience_mode: "employees", employee_ids: [EMPLOYEE] }).success,
    ).toBe(false);
    expect(
      RequestAnnouncementCreateSchema.safeParse({ title: "t", body: "b", ack_required: false, audience_mode: "employees", employee_ids: [EMPLOYEE] }).success,
    ).toBe(true);
    expect(
      RequestAnnouncementCreateSchema.safeParse({ title: "t", body: "b", ack_required: false, audience_mode: "employees" }).success,
    ).toBe(false);
  });

  test("the mode filters needs a company or the choice of every company", () => {
    expect(
      RequestAnnouncementCreateSchema.safeParse({ title: "t", body: "b", ack_required: false, audience_mode: "filters" }).success,
    ).toBe(false);
    expect(
      RequestAnnouncementCreateSchema.safeParse({ title: "t", body: "b", ack_required: false, audience_mode: "filters", all_companies: true }).success,
    ).toBe(true);
    expect(
      RequestAnnouncementCreateSchema.safeParse({ ...createBody, all_companies: true }).success,
    ).toBe(false);
  });

  test("an unknown key or a bad id fails; the unrefined base stays extendable (FF02)", () => {
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, created_by: "x" }).success).toBe(false);
    expect(RequestAnnouncementCreateSchema.safeParse({ ...createBody, company_ids: ["x"] }).success).toBe(false);
    expect(RequestAnnouncementCreateBaseSchema.extend({}).shape.title).toBeDefined();
  });
});

describe("RequestAnnouncementUpdateSchema", () => {
  test("an empty body fails and one changed field passes", () => {
    expect(RequestAnnouncementUpdateSchema.safeParse({}).success).toBe(false);
    expect(RequestAnnouncementUpdateSchema.safeParse({ title: "Judul baru" }).success).toBe(true);
    expect(RequestAnnouncementUpdateBaseSchema.extend({}).shape.body).toBeDefined();
  });

  test("an empty date becomes null and a missing key stays missing", () => {
    const body = toRequestAnnouncementUpdate(RequestAnnouncementUpdateSchema.parse({ due_date: "", display_ends_at: "" }));
    expect(body.due_date).toBeNull();
    expect(body.display_ends_at).toBeNull();
    expect(body.title).toBeUndefined();
  });
});

describe("RequestAnnouncementScheduleSchema", () => {
  test("publish_at is an RFC 3339 time and the key is a GUID", () => {
    expect(RequestAnnouncementScheduleSchema.safeParse({ publish_at: "2027-03-01T08:00:00+07:00", idempotency_key: KEY }).success).toBe(true);
    expect(RequestAnnouncementScheduleSchema.safeParse({ publish_at: "besok", idempotency_key: KEY }).success).toBe(false);
    expect(RequestAnnouncementScheduleSchema.safeParse({ publish_at: "2027-03-01T08:00:00Z", idempotency_key: "x" }).success).toBe(false);
  });
});

describe("RequestAnnouncementAcknowledgeSchema (AC30)", () => {
  test("it holds the version and the hash only", () => {
    const body = toRequestAnnouncementAcknowledge(
      RequestAnnouncementAcknowledgeSchema.parse({ version_id: VERSION, content_hash: HASH }),
    );
    expect(body).toEqual({ version_id: VERSION, content_hash: HASH });
  });

  test("an employee id, a short hash, or an upper-case hash fails", () => {
    expect(
      RequestAnnouncementAcknowledgeSchema.safeParse({ version_id: VERSION, content_hash: HASH, employee_id: EMPLOYEE }).success,
    ).toBe(false);
    expect(RequestAnnouncementAcknowledgeSchema.safeParse({ version_id: VERSION, content_hash: "abc" }).success).toBe(false);
    expect(RequestAnnouncementAcknowledgeSchema.safeParse({ version_id: VERSION, content_hash: "A".repeat(64) }).success).toBe(false);
  });
});

describe("QueryAnnouncementSchema (URL filter of /announcement)", () => {
  test("an empty URL gives the default page size 25", () => {
    const parsed = QueryAnnouncementSchema.parse({});
    expect(parsed.take).toBe(25);
    expect(parsed.page ?? 1).toBe(1);
  });

  test("URL strings become numbers and the filters pass", () => {
    const parsed = QueryAnnouncementSchema.parse({
      status: "PUBLISHED",
      company_id: COMPANY,
      page: "2",
      take: "50",
      sortBy: "title",
      sortOrder: "asc",
    });
    expect(parsed).toMatchObject({ status: "PUBLISHED", page: 2, take: 50, sortBy: "title", sortOrder: "asc" });
    expect(toAnnouncementQuery(parsed).company_id).toBe(COMPANY);
  });

  test("take 500 passes, 501 and 0 fail; SUPERSEDED is not a list status; the window is capped", () => {
    expect(QueryAnnouncementSchema.safeParse({ take: "500" }).success).toBe(true);
    expect(QueryAnnouncementSchema.safeParse({ take: "501" }).success).toBe(false);
    expect(QueryAnnouncementSchema.safeParse({ take: "0" }).success).toBe(false);
    expect(QueryAnnouncementSchema.safeParse({ status: "SUPERSEDED" }).success).toBe(false);
    expect(QueryAnnouncementSchema.safeParse({ sortBy: "salary" }).success).toBe(false);
    expect(QueryAnnouncementSchema.safeParse({ page: "21", take: "500" }).success).toBe(false);
  });
});

describe("QueryAnnouncementDetailSchema (URL state of /announcement/$id)", () => {
  test("an empty URL passes and the recipient filter maps to the query", () => {
    expect(QueryAnnouncementDetailSchema.safeParse({}).success).toBe(true);
    const parsed = QueryAnnouncementDetailSchema.parse({ version: "2", ack_status: "pending", ack_page: "3", ack_take: "25" });
    expect(parsed).toMatchObject({ version: 2, ack_status: "pending", ack_page: 3, ack_take: 25 });
    expect(toRecipientsQuery(parsed)).toEqual({ status: "pending", page: 3, take: 25 });
  });

  test("a bad version, filter, or page size fails", () => {
    expect(QueryAnnouncementDetailSchema.safeParse({ version: "0" }).success).toBe(false);
    expect(QueryAnnouncementDetailSchema.safeParse({ ack_status: "done" }).success).toBe(false);
    expect(QueryAnnouncementDetailSchema.safeParse({ ack_take: "501" }).success).toBe(false);
  });
});
