import { describe, expect, test } from "bun:test";
import {
  ParamNotificationSchema,
  QueryNotificationSchema,
  ResponseNotificationListSchema,
  ResponseNotificationSchema,
  ResponseNotificationUnreadCountSchema,
} from "./notification.schema.js";

const row = {
  slug: "n-1",
  type: "GENERAL",
  title: "Pengajuan cuti disetujui",
  message: "Pengajuan cuti Anda untuk 2 hari sudah disetujui.",
  link: "/me",
  created_at: "2026-12-11T08:00:00.000Z",
  read_at: null,
};

describe("QueryNotificationSchema", () => {
  test("defaults page 1 and take 50", () => {
    const parsed = QueryNotificationSchema.parse({});
    expect(parsed.page).toBe(1);
    expect(parsed.take).toBe(50);
  });

  test("take 500 passes, 501 and 0 fail", () => {
    expect(QueryNotificationSchema.safeParse({ take: "500" }).success).toBe(true);
    expect(QueryNotificationSchema.safeParse({ take: "501" }).success).toBe(false);
    expect(QueryNotificationSchema.safeParse({ take: "0" }).success).toBe(false);
  });

  test("rejects a window above MAX_LIST_WINDOW", () => {
    expect(QueryNotificationSchema.safeParse({ page: "21", take: "500" }).success).toBe(false);
  });

  test("rejects an unknown param", () => {
    expect(QueryNotificationSchema.safeParse({ account_id: "x" }).success).toBe(false);
  });
});

describe("ParamNotificationSchema", () => {
  test("requires a slug and rejects unknown keys", () => {
    expect(ParamNotificationSchema.safeParse({ slug: "n-1" }).success).toBe(true);
    expect(ParamNotificationSchema.safeParse({ slug: "" }).success).toBe(false);
    expect(ParamNotificationSchema.safeParse({ slug: "n-1", x: 1 }).success).toBe(false);
  });
});

describe("response schemas", () => {
  test("row converts dates and keeps null read_at", () => {
    const parsed = ResponseNotificationSchema.parse(row);
    expect(parsed.created_at).toBeInstanceOf(Date);
    expect(parsed.read_at).toBeNull();
  });

  test("row accepts a read_at date", () => {
    const parsed = ResponseNotificationSchema.parse({ ...row, read_at: "2026-12-11T09:00:00.000Z" });
    expect(parsed.read_at).toBeInstanceOf(Date);
  });

  test("row rejects an unknown type", () => {
    expect(ResponseNotificationSchema.safeParse({ ...row, type: "X" }).success).toBe(false);
  });

  test("list has items, total, page, take", () => {
    const parsed = ResponseNotificationListSchema.parse({ items: [row], total: 1, page: 1, take: 50 });
    expect(parsed.items).toHaveLength(1);
  });

  test("unread count is a non-negative integer", () => {
    expect(ResponseNotificationUnreadCountSchema.parse({ unread_count: 0 }).unread_count).toBe(0);
    expect(ResponseNotificationUnreadCountSchema.safeParse({ unread_count: -1 }).success).toBe(false);
  });
});

