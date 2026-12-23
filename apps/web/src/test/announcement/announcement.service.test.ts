import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/announcement/announcement.functions", () => ({
  announcementListFn: vi.fn(),
  announcementCreateFn: vi.fn(),
  announcementDetailFn: vi.fn(),
  announcementVersionFn: vi.fn(),
  announcementUpdateVersionFn: vi.fn(),
  announcementDeleteVersionFn: vi.fn(),
  announcementCreateCorrectionFn: vi.fn(),
  announcementPublishFn: vi.fn(),
  announcementScheduleFn: vi.fn(),
  announcementCancelScheduleFn: vi.fn(),
  announcementExpireFn: vi.fn(),
  announcementArchiveFn: vi.fn(),
  announcementRecipientsFn: vi.fn(),
  announcementAudienceCountFn: vi.fn(),
  announcementEmployeeLookupFn: vi.fn(),
  announcementFormConfigFn: vi.fn(),
}));

import { ApiClientError } from "@/lib/api-error";
import * as fns from "@/features/announcement/announcement.functions";
import * as announcementService from "@/features/announcement/announcement.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, body?: unknown) => ({ ok: false, status, message, body }) as never;

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const COMPANY = "22222222-2222-4222-8222-222222222222";
const KEY = "33333333-3333-4333-8333-333333333333";

describe("announcementService reads (AC9, AC12, AC36)", () => {
  it("list sends the URL filters through the shared query helper", async () => {
    const page = { items: [], total: 0, page: 2, take: 25, query: {} };
    vi.mocked(fns.announcementListFn).mockResolvedValueOnce(ok(page));
    const result = await announcementService.list({ status: "PUBLISHED", company_id: COMPANY, page: 2, take: 25 });
    expect(vi.mocked(fns.announcementListFn).mock.calls).toEqual([
      [
        {
          data: {
            query: {
              status: "PUBLISHED",
              company_id: COMPANY,
              page: 2,
              take: 25,
              sortBy: undefined,
              sortOrder: undefined,
            },
          },
        },
      ],
    ]);
    expect(result).toBe(page);
  });

  it("list throws ApiClientError 403 without announcement:read", async () => {
    vi.mocked(fns.announcementListFn).mockResolvedValueOnce(fail(403, "Forbidden"));
    const error = await announcementService.list().catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(403);
  });

  it("detail passes the id as a path param and throws 404 for an out-of-scope id (AC12)", async () => {
    vi.mocked(fns.announcementDetailFn).mockResolvedValueOnce(ok({ id: ID }));
    await announcementService.detail(ID);
    expect(vi.mocked(fns.announcementDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);

    vi.mocked(fns.announcementDetailFn).mockResolvedValueOnce(fail(404, "Not found"));
    const error = await announcementService.detail(ID).catch((e: unknown) => e);
    expect((error as ApiClientError).status).toBe(404);
  });

  it("version passes id and number as path params", async () => {
    vi.mocked(fns.announcementVersionFn).mockResolvedValueOnce(ok({ number: 2 }));
    await announcementService.version(ID, 2);
    expect(vi.mocked(fns.announcementVersionFn).mock.calls).toEqual([[{ data: { params: { id: ID, number: 2 } } }]]);
  });

  it("recipients maps the URL state of the detail to the recipient query (AC9)", async () => {
    vi.mocked(fns.announcementRecipientsFn).mockResolvedValueOnce(ok({ items: [] }));
    await announcementService.recipients(ID, 1, { ack_status: "pending", ack_page: 3, ack_take: 25 });
    expect(vi.mocked(fns.announcementRecipientsFn).mock.calls).toEqual([
      [{ data: { params: { id: ID, number: 1 }, query: { status: "pending", page: 3, take: 25 } } }],
    ]);
  });

  it("formConfig, audienceCount, and employeeLookup call their own functions", async () => {
    vi.mocked(fns.announcementFormConfigFn).mockResolvedValueOnce(ok({ ack_required_default: false, default_display_days: 14 }));
    vi.mocked(fns.announcementAudienceCountFn).mockResolvedValueOnce(ok({ matching_count: 12, fixed: false }));
    vi.mocked(fns.announcementEmployeeLookupFn).mockResolvedValueOnce(ok({ items: [] }));
    await announcementService.formConfig();
    await announcementService.audienceCount({ audience_mode: "filters", all_companies: true });
    await announcementService.employeeLookup({ search: "bud", take: 10 });
    expect(vi.mocked(fns.announcementFormConfigFn).mock.calls).toEqual([[{ data: {} }]]);
    expect(vi.mocked(fns.announcementAudienceCountFn).mock.calls).toEqual([
      [{ data: { query: { audience_mode: "filters", all_companies: true } } }],
    ]);
    expect(vi.mocked(fns.announcementEmployeeLookupFn).mock.calls).toEqual([[{ data: { query: { search: "bud", take: 10 } } }]]);
  });
});

describe("announcementService writes (AC1, AC2, AC5, AC19, AC20, AC22)", () => {
  const draft = {
    title: "Libur",
    body: "Halo **tim**",
    ack_required: false,
    audience_mode: "filters",
    all_companies: true,
  } as const;

  it("create sends the body unchanged", async () => {
    vi.mocked(fns.announcementCreateFn).mockResolvedValueOnce(ok({ id: ID }));
    await announcementService.create({ ...draft });
    expect(vi.mocked(fns.announcementCreateFn).mock.calls).toEqual([[{ data: { body: { ...draft } } }]]);
  });

  it("create throws ApiClientError 422 with the body details (AC2, AC52)", async () => {
    vi.mocked(fns.announcementCreateFn).mockResolvedValueOnce(
      fail(422, "Validation failed", { code: "VALIDATION_ERROR", details: [{ path: "body", message: "Tautan harus https" }] }),
    );
    const error = await announcementService.create({ ...draft }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(422);
  });

  it("updateVersion sends id, number, and the partial body", async () => {
    vi.mocked(fns.announcementUpdateVersionFn).mockResolvedValueOnce(ok({ number: 1 }));
    await announcementService.updateVersion(ID, 1, { title: "Baru" });
    expect(vi.mocked(fns.announcementUpdateVersionFn).mock.calls).toEqual([
      [{ data: { params: { id: ID, number: 1 }, body: { title: "Baru" } } }],
    ]);
  });

  it("updateVersion throws 409 NOT_DRAFT", async () => {
    vi.mocked(fns.announcementUpdateVersionFn).mockResolvedValueOnce(fail(409, "Not a draft", { code: "NOT_DRAFT" }));
    const error = await announcementService.updateVersion(ID, 1, { title: "x" }).catch((e: unknown) => e);
    expect((error as ApiClientError).status).toBe(409);
  });

  it("deleteVersion sends id and number and returns nothing for a 204", async () => {
    vi.mocked(fns.announcementDeleteVersionFn).mockResolvedValueOnce(ok(null));
    await expect(announcementService.deleteVersion(ID, 1)).resolves.toBeUndefined();
    expect(vi.mocked(fns.announcementDeleteVersionFn).mock.calls).toEqual([[{ data: { params: { id: ID, number: 1 } } }]]);
  });

  it("createCorrection sends no body (AC5)", async () => {
    vi.mocked(fns.announcementCreateCorrectionFn).mockResolvedValueOnce(ok({ number: 2 }));
    await announcementService.createCorrection(ID);
    expect(vi.mocked(fns.announcementCreateCorrectionFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
  });

  it.each([
    ["publish", fns.announcementPublishFn, { idempotency_key: KEY }],
    ["expire", fns.announcementExpireFn, { idempotency_key: KEY }],
    ["archive", fns.announcementArchiveFn, { idempotency_key: KEY }],
    ["schedule", fns.announcementScheduleFn, { idempotency_key: KEY, publish_at: "2027-01-05T08:00:00+07:00" }],
  ] as const)("%s sends the path params and the key in the body (FS10)", async (name, fn, body) => {
    vi.mocked(fn).mockResolvedValueOnce(ok({ number: 1 }));
    await announcementService[name](ID, 1, body as never);
    expect(vi.mocked(fn).mock.calls).toEqual([[{ data: { params: { id: ID, number: 1 }, body } }]]);
  });

  it("publish throws 409 IDEMPOTENCY_CONFLICT as ApiClientError", async () => {
    vi.mocked(fns.announcementPublishFn).mockResolvedValueOnce(fail(409, "Conflict", { code: "IDEMPOTENCY_CONFLICT" }));
    const error = await announcementService.publish(ID, 1, { idempotency_key: KEY }).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(409);
  });

  it("cancelSchedule sends id and number only (AC20)", async () => {
    vi.mocked(fns.announcementCancelScheduleFn).mockResolvedValueOnce(ok({ number: 1 }));
    await announcementService.cancelSchedule(ID, 1);
    expect(vi.mocked(fns.announcementCancelScheduleFn).mock.calls).toEqual([[{ data: { params: { id: ID, number: 1 } } }]]);
  });
});
