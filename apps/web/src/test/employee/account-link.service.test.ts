import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

const fns = vi.hoisted(() => ({
  employeeAccountLinkIssueFn: vi.fn(),
  employeeAccountLinkVoidFn: vi.fn(),
  employeeAccountLinkBulkFn: vi.fn(),
  employeeAccountLinkPreviewFn: vi.fn(),
  employeeSelectionFn: vi.fn(),
}));
vi.mock("@/features/employee/employee.functions", () => fns);

import * as employeeService from "@/features/employee/employee.service";

const ID = "11111111-1111-4111-8111-111111111111";
const LINK_ID = "22222222-2222-4222-8222-222222222222";
const ISSUED = { link: `https://hris.example/aktivasi#t=${"D".repeat(43)}`, purpose: "ACTIVATE", expires_at: "2026-12-31T03:00:00Z", whatsapp_number: null };

afterEach(() => vi.clearAllMocks());

describe("employee.service issueAccountLink (AA-AC3, AA-AC36)", () => {
  it("sends no body for a first link", async () => {
    fns.employeeAccountLinkIssueFn.mockResolvedValue({ ok: true, data: ISSUED });
    await expect(employeeService.issueAccountLink(ID)).resolves.toEqual(ISSUED);
    expect(fns.employeeAccountLinkIssueFn.mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    expect(fns.employeeAccountLinkIssueFn.mock.calls[0]?.[0].data.body).toBeUndefined();
  });

  it("sends replace_link_id only when the caller passes the id of a confirmed state", async () => {
    fns.employeeAccountLinkIssueFn.mockResolvedValue({ ok: true, data: ISSUED });
    await employeeService.issueAccountLink(ID, { replace_link_id: LINK_ID });
    expect(fns.employeeAccountLinkIssueFn.mock.calls).toEqual([[{ data: { params: { id: ID }, body: { replace_link_id: LINK_ID } } }]]);
  });

  it("throws ApiClientError for 409 LINK_CHANGED with its body", async () => {
    fns.employeeAccountLinkIssueFn.mockResolvedValue({ ok: false, status: 409, message: "Changed", body: { code: "LINK_CHANGED" } });
    await expect(employeeService.issueAccountLink(ID, { replace_link_id: LINK_ID })).rejects.toMatchObject({
      status: 409,
      body: { code: "LINK_CHANGED" },
    });
  });

  it("lets a lost answer reject with the raw error", async () => {
    fns.employeeAccountLinkIssueFn.mockRejectedValue(new TypeError("Failed to fetch"));
    await expect(employeeService.issueAccountLink(ID)).rejects.toBeInstanceOf(TypeError);
  });
});

describe("employee.service voidAccountLink (AA-AC8)", () => {
  it("sends link_id as the query of the void call", async () => {
    fns.employeeAccountLinkVoidFn.mockResolvedValue({ ok: true, data: { success: true } });
    await employeeService.voidAccountLink(ID, LINK_ID);
    expect(fns.employeeAccountLinkVoidFn.mock.calls).toEqual([[{ data: { params: { id: ID }, query: { link_id: LINK_ID } } }]]);
  });

  it("throws ApiClientError for 409 LINK_NOT_LIVE", async () => {
    fns.employeeAccountLinkVoidFn.mockResolvedValue({ ok: false, status: 409, message: "Not live", body: { code: "LINK_NOT_LIVE" } });
    const error = await employeeService.voidAccountLink(ID, LINK_ID).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 409 });
  });
});

describe("employee.service bulk, preview, selection", () => {
  it("bulkAccountLinks sends the ids and returns the result with links", async () => {
    const bulk = { items: [], counts: { selected: 1, created: 0, skipped: 1, failed: 0 } };
    fns.employeeAccountLinkBulkFn.mockResolvedValue({ ok: true, data: bulk });
    await expect(employeeService.bulkAccountLinks([ID])).resolves.toEqual(bulk);
    expect(fns.employeeAccountLinkBulkFn.mock.calls).toEqual([[{ data: { body: { employee_ids: [ID] } } }]]);
  });

  it("previewAccountLinks sends the exact ids (AA-AC38)", async () => {
    const preview = { eligible: 1, items: [{ employee_id: ID, skip_reason: null }] };
    fns.employeeAccountLinkPreviewFn.mockResolvedValue({ ok: true, data: preview });
    await expect(employeeService.previewAccountLinks([ID])).resolves.toEqual(preview);
    expect(fns.employeeAccountLinkPreviewFn.mock.calls).toEqual([[{ data: { body: { employee_ids: [ID] } } }]]);
  });

  it("selection sends the list filters as the query", async () => {
    const answer = { ids: [ID], total: 1, capped: false };
    fns.employeeSelectionFn.mockResolvedValue({ ok: true, data: answer });
    await expect(employeeService.selection({ status: "ACTIVE", sortBy: "full_name", sortOrder: "desc" })).resolves.toEqual(answer);
    expect(fns.employeeSelectionFn.mock.calls).toEqual([[{ data: { query: { status: "ACTIVE", sortBy: "full_name", sortOrder: "desc" } } }]]);
  });
});
