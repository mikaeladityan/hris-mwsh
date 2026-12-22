import { describe, expect, it, vi } from "vitest";
import {
  PublishFormSchema,
  toSchedulePublishAt,
  AnnouncementFormSchema,
  defaultDisplayEndsOn,
  toAnnouncementCreateRequest,
  toAnnouncementFormValues,
  toAnnouncementUpdateRequest,
  toDisplayEndsAt,
  type AnnouncementFormValues,
} from "@/features/announcement/announcement.schema";
import type { ResponseAnnouncementDTO } from "@/lib/contract-types";

const CO = "22222222-2222-4222-8222-222222222222";
const EMP = "33333333-3333-4333-8333-333333333333";

const base = (patch: Partial<AnnouncementFormValues> = {}): AnnouncementFormValues => ({
  title: "Libur Akhir Tahun",
  body: "Halo **tim**",
  ack_required: false,
  due_date: "",
  display_ends_on: "",
  audience_mode: "filters",
  all_companies: false,
  company_ids: [CO],
  employee_type_ids: [],
  division_ids: [],
  position_ids: [],
  location_ids: [],
  employee_ids: [],
  ...patch,
});

const issues = (values: AnnouncementFormValues) => {
  const result = AnnouncementFormSchema.safeParse(values);
  return result.success ? [] : result.error.issues.map((issue) => [issue.path.join("."), issue.message]);
};

describe("AnnouncementFormSchema limits (AC2, BR26)", () => {
  it("accepts a valid filters draft", () => {
    expect(issues(base())).toEqual([]);
  });

  it("rejects a title of 201 characters and a body of 20,001", () => {
    expect(issues(base({ title: "a".repeat(201) }))).toContainEqual(["title", "Judul maksimal 200 karakter"]);
    expect(issues(base({ body: "a".repeat(20001) }))).toContainEqual(["body", "Isi pengumuman maksimal 20.000 karakter"]);
  });

  it("accepts the limits themselves", () => {
    expect(issues(base({ title: "a".repeat(200), body: "a".repeat(20000) }))).toEqual([]);
  });

  it("requires a title and a body", () => {
    expect(issues(base({ title: "", body: "" }))).toEqual(
      expect.arrayContaining([
        ["title", "Judul wajib diisi"],
        ["body", "Isi pengumuman wajib diisi"],
      ]),
    );
  });

  it("reports each rule once (no duplicate from the shared check)", () => {
    const found = issues(base({ title: "a".repeat(201) })).filter(([path]) => path === "title");
    expect(found).toHaveLength(1);
  });
});

describe("AnnouncementFormSchema audience rules (BR6, AC11)", () => {
  it("rejects a list of employees together with a type filter", () => {
    const found = issues(base({ audience_mode: "employees", company_ids: [], employee_ids: [EMP], employee_type_ids: [CO] }));
    expect(found).toContainEqual(["audience_mode", "Pilih satu mode audiens"]);
  });

  it("the mode filters needs a company or every company", () => {
    expect(issues(base({ company_ids: [] }))).toContainEqual(["company_ids", "Pilih minimal satu perusahaan atau semua perusahaan"]);
    expect(issues(base({ company_ids: [], all_companies: true }))).toEqual([]);
  });

  it("every company cannot join a company choice", () => {
    expect(issues(base({ all_companies: true }))).toContainEqual([
      "company_ids",
      "Semua perusahaan tidak bisa digabung dengan pilihan perusahaan",
    ]);
  });

  it("the mode employees needs at least one employee and holds no company", () => {
    expect(issues(base({ audience_mode: "employees", company_ids: [], employee_ids: [] }))).toContainEqual([
      "employee_ids",
      "Pilih minimal satu karyawan",
    ]);
    expect(issues(base({ audience_mode: "employees", company_ids: [], employee_ids: [EMP] }))).toEqual([]);
  });
});

describe("AnnouncementFormSchema acknowledgement rule (BR22, AC21, AC35)", () => {
  it("a due date needs the flag", () => {
    expect(issues(base({ due_date: "2027-03-15" }))).toContainEqual(["due_date", "Tenggat hanya untuk pengumuman yang wajib dikonfirmasi"]);
    expect(issues(base({ due_date: "2027-03-15", ack_required: true }))).toEqual([]);
  });

  it("rejects a malformed display end date", () => {
    expect(issues(base({ display_ends_on: "15-03-2027" })).some(([path]) => path === "display_ends_on")).toBe(true);
  });
});

describe("display end helpers (AC21)", () => {
  it("toDisplayEndsAt turns a business date into the end of that day in WIB, or null", () => {
    expect(toDisplayEndsAt("2027-03-15")).toBe("2027-03-15T23:59:59+07:00");
    expect(toDisplayEndsAt("")).toBeNull();
    expect(toDisplayEndsAt(undefined)).toBeNull();
  });

  it("defaultDisplayEndsOn adds the Settings days to today in WIB", () => {
    // 2027-03-01 00:30 WIB is still 2027-02-28 in UTC: the business day is the WIB day.
    expect(defaultDisplayEndsOn(14, new Date("2027-02-28T17:30:00.000Z"))).toBe("2027-03-15");
    expect(defaultDisplayEndsOn(0, new Date("2027-03-01T05:00:00.000Z"))).toBe("2027-03-01");
  });
});

describe("toAnnouncementCreateRequest (AC1: the contract names; AC35: explicit values)", () => {
  it("sends every field explicitly and turns empty values into null or empty lists", () => {
    expect(toAnnouncementCreateRequest(base())).toEqual({
      title: "Libur Akhir Tahun",
      body: "Halo **tim**",
      ack_required: false,
      due_date: null,
      display_ends_at: null,
      audience_mode: "filters",
      all_companies: false,
      company_ids: [CO],
      employee_type_ids: [],
      division_ids: [],
      position_ids: [],
      location_ids: [],
      employee_ids: [],
    });
  });

  it("sends the due date and the display end as wire values", () => {
    const request = toAnnouncementCreateRequest(base({ ack_required: true, due_date: "2027-03-15", display_ends_on: "2027-03-20" }));
    expect(request).toMatchObject({ ack_required: true, due_date: "2027-03-15", display_ends_at: "2027-03-20T23:59:59+07:00" });
  });
});

describe("toAnnouncementUpdateRequest (BR10)", () => {
  it("sends the audience too while the recipients are not fixed", () => {
    const request = toAnnouncementUpdateRequest(base({ title: "Baru" }), { audienceLocked: false });
    expect(request).toMatchObject({ title: "Baru", audience_mode: "filters", company_ids: [CO] });
  });

  it("leaves the audience out once the recipients are fixed", () => {
    const request = toAnnouncementUpdateRequest(base({ title: "Baru" }), { audienceLocked: true });
    expect(request).toEqual({
      title: "Baru",
      body: "Halo **tim**",
      ack_required: false,
      due_date: null,
      display_ends_at: null,
    });
    expect(Object.keys(request)).not.toContain("audience_mode");
  });
});

describe("toAnnouncementFormValues", () => {
  const detail = {
    id: "an-1",
    audience: {
      audience_mode: "filters",
      all_companies: false,
      companies: [{ id: CO, code: "MJ", name: "PT Maju" }],
      employee_types: [{ id: "t1", name: "Tetap" }],
      divisions: [],
      positions: [],
      locations: [],
      employees: [],
    },
    recipients_fixed_at: null,
  } as unknown as ResponseAnnouncementDTO;
  const version = {
    title: "Libur",
    body: "Isi",
    ack_required: true,
    due_date: "2027-03-15",
    display_ends_at: "2027-03-20T16:59:59.000Z",
  } as Parameters<typeof toAnnouncementFormValues>[1];

  it("maps the stored version and audience to form values (display end as a WIB date)", () => {
    expect(toAnnouncementFormValues(detail, version)).toEqual({
      title: "Libur",
      body: "Isi",
      ack_required: true,
      due_date: "2027-03-15",
      display_ends_on: "2027-03-20",
      audience_mode: "filters",
      all_companies: false,
      company_ids: [CO],
      employee_type_ids: ["t1"],
      division_ids: [],
      position_ids: [],
      location_ids: [],
      employee_ids: [],
    });
  });

  it("uses empty strings for a version without a due date or a display end", () => {
    const values = toAnnouncementFormValues(detail, { ...version, due_date: null, display_ends_at: null });
    expect(values.due_date).toBe("");
    expect(values.display_ends_on).toBe("");
  });
});

describe("PublishFormSchema (AC18)", () => {
  it("accepts publish now without a time", () => {
    expect(PublishFormSchema.safeParse({ mode: "now" }).success).toBe(true);
  });

  it("needs a day and a time to schedule", () => {
    const result = PublishFormSchema.safeParse({ mode: "schedule", publish_date: "", publish_time: "" });
    expect(result.success).toBe(false);
    const messages = result.error?.issues.map((issue) => issue.message);
    expect(messages).toEqual(["Tanggal terbit wajib diisi", "Jam terbit wajib diisi"]);
  });

  it("rejects a time in the past and accepts a time in the future", () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-23T03:00:00.000Z"));
    try {
      const past = PublishFormSchema.safeParse({ mode: "schedule", publish_date: "2026-12-23", publish_time: "09:00" });
      expect(past.error?.issues.map((issue) => issue.message)).toEqual(["Waktu terbit harus di masa depan"]);
      expect(PublishFormSchema.safeParse({ mode: "schedule", publish_date: "2026-12-24", publish_time: "09:00" }).success).toBe(true);
    } finally {
      vi.useRealTimers();
    }
  });

  it.each(["America/Los_Angeles", "Pacific/Auckland", "Asia/Jakarta"])(
    "judges the schedule in WIB, whatever the device zone is (%s)",
    (zone) => {
      const original = process.env.TZ;
      process.env.TZ = zone;
      vi.useFakeTimers({ toFake: ["Date"] });
      // 03:00 UTC is 10:00 WIB.
      vi.setSystemTime(new Date("2026-12-23T03:00:00.000Z"));
      try {
        const at = (publish_time: string) => PublishFormSchema.safeParse({ mode: "schedule", publish_date: "2026-12-23", publish_time }).success;
        expect(at("09:59")).toBe(false);
        expect(at("10:01")).toBe(true);
      } finally {
        vi.useRealTimers();
        if (original === undefined) delete process.env.TZ;
        else process.env.TZ = original;
      }
    },
  );

  it("rejects a bad time text", () => {
    expect(PublishFormSchema.safeParse({ mode: "schedule", publish_date: "2027-01-05", publish_time: "25:00" }).success).toBe(false);
  });

  it("builds the wire time in WIB", () => {
    expect(toSchedulePublishAt({ publish_date: "2027-01-05", publish_time: "09:30" })).toBe("2027-01-05T09:30:00+07:00");
  });
});
