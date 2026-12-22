import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/rbac/account/account.functions", () => ({
    accountListFn: vi.fn(),
    accountAssignRoleFn: vi.fn(),
    accountCompaniesFn: vi.fn(),
    accountReplaceCompaniesFn: vi.fn(),
}));

import * as fns from "@/features/rbac/account/account.functions";
import * as accountService from "@/features/rbac/account/account.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.resetAllMocks());

const ACCOUNT = "11111111-1111-4111-8111-111111111111";
const COMPANY = "33333333-3333-4333-8333-333333333333";
const REQUEST_KEY = "22222222-2222-4222-8222-222222222222";

describe("accountService company access", () => {
    it("companies sends the account id as a path param", async () => {
        vi.mocked(fns.accountCompaniesFn).mockResolvedValueOnce(ok({ company_ids: [], has_all_companies: false, companies: [] }));
        const result = await accountService.companies(ACCOUNT);
        expect(vi.mocked(fns.accountCompaniesFn).mock.calls).toEqual([[{ data: { params: { id: ACCOUNT } } }]]);
        expect(result.has_all_companies).toBe(false);
    });

    it("replaceCompanies sends company_ids and the idempotency_key", async () => {
        vi.mocked(fns.accountReplaceCompaniesFn).mockResolvedValueOnce(ok({ company_ids: [COMPANY], has_all_companies: false, companies: [] }));
        const body = { company_ids: [COMPANY], idempotency_key: REQUEST_KEY };
        await accountService.replaceCompanies(ACCOUNT, body);
        expect(vi.mocked(fns.accountReplaceCompaniesFn).mock.calls).toEqual([
            [{ data: { params: { id: ACCOUNT }, body } }],
        ]);
    });

    it("replaceCompanies throws ApiClientError 403 without the permission", async () => {
        vi.mocked(fns.accountReplaceCompaniesFn).mockResolvedValueOnce({ ok: false, status: 403, message: "Forbidden" } as never);
        await expect(accountService.replaceCompanies(ACCOUNT, { company_ids: [], idempotency_key: REQUEST_KEY })).rejects.toMatchObject({ status: 403 });
    });
});
