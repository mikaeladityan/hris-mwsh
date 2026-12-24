import { afterEach, describe, expect, it, vi } from "vitest";

const fns = vi.hoisted(() => ({
  userAccessLinkIssueFn: vi.fn(),
  userAccessLinkVoidFn: vi.fn(),
}));
vi.mock("@/features/user/user.functions", () => fns);

import * as userService from "@/features/user/user.service";
import { ApiClientError } from "@/lib/api-error";

const ID = "33333333-3333-4333-8333-333333333333";
const LINK_ID = "44444444-4444-4444-8444-444444444444";
const ISSUED = { link: `https://hris.example/aktivasi#t=${"F".repeat(43)}`, purpose: "RESET", expires_at: "2026-12-24T04:00:00Z", whatsapp_number: "628123456789" };

afterEach(() => vi.clearAllMocks());

describe("user.service issueAccessLink (AA-AC15)", () => {
  it("sends no body for a first link", async () => {
    fns.userAccessLinkIssueFn.mockResolvedValue({ ok: true, data: ISSUED });
    await expect(userService.issueAccessLink(ID)).resolves.toEqual(ISSUED);
    expect(fns.userAccessLinkIssueFn.mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    expect(fns.userAccessLinkIssueFn.mock.calls[0]?.[0].data.body).toBeUndefined();
  });

  it("sends replace_link_id only from a confirmed state", async () => {
    fns.userAccessLinkIssueFn.mockResolvedValue({ ok: true, data: ISSUED });
    await userService.issueAccessLink(ID, { replace_link_id: LINK_ID });
    expect(fns.userAccessLinkIssueFn.mock.calls).toEqual([[{ data: { params: { id: ID }, body: { replace_link_id: LINK_ID } } }]]);
  });

  it("throws ApiClientError for 409 ACCOUNT_MANAGED_BY_EMPLOYEE", async () => {
    fns.userAccessLinkIssueFn.mockResolvedValue({ ok: false, status: 409, message: "Managed", body: { code: "ACCOUNT_MANAGED_BY_EMPLOYEE" } });
    const failure = userService.issueAccessLink(ID);
    await expect(failure).rejects.toBeInstanceOf(ApiClientError);
    await expect(failure).rejects.toMatchObject({ status: 409, body: { code: "ACCOUNT_MANAGED_BY_EMPLOYEE" } });
  });
});

describe("user.service voidAccessLink", () => {
  it("sends link_id as the query", async () => {
    fns.userAccessLinkVoidFn.mockResolvedValue({ ok: true, data: { success: true } });
    await userService.voidAccessLink(ID, LINK_ID);
    expect(fns.userAccessLinkVoidFn.mock.calls).toEqual([[{ data: { params: { id: ID }, query: { link_id: LINK_ID } } }]]);
  });
});

describe("user.service no longer has the typed-password reset (UA-AC2, plan N5)", () => {
  it("exposes no resetPassword function: the web callers went in T27", () => {
    expect("resetPassword" in userService).toBe(false);
  });
});
