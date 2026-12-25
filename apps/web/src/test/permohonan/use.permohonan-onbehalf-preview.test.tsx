/** @vitest-environment jsdom */
// The preview of HR on behalf (permohonan ui.md → HR create): it needs the key `permohonan:create:onbehalf`, waits while the
// body is null, and never stays stale (a rule answer is not cached).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/permohonan/permohonan.service", () => ({ previewOnBehalf: vi.fn() }));

import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import * as permohonanService from "@/features/permohonan/permohonan.service";
import { permohonanQueries } from "@/features/permohonan/permohonan.queries";
import { usePermohonanPreviewOnBehalf } from "@/features/permohonan/use.permohonan";
import type { RequestPermohonanPreviewOnBehalfDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const BODY: RequestPermohonanPreviewOnBehalfDTO = {
    employee_id: "11111111-1111-4111-8111-111111111111",
    kind: "DAY_CHANGE",
    work_date: "2027-02-01",
    change_kind: "DAY_OFF",
};

const user = (permissions: string[]): AuthUser => ({
    id: "u1",
    email: "a@b.com",
    status: "ACTIVE",
    role: "STAFF",
    permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});

function setup(account: AuthUser) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const store = createStore();
    store.set(currentUserAtom, account);
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { wrapper };
}

afterEach(() => vi.resetAllMocks());

describe("usePermohonanPreviewOnBehalf", () => {
    it("sends no request without the key", () => {
        const { wrapper } = setup(user([]));
        renderHook(() => usePermohonanPreviewOnBehalf(BODY), { wrapper });
        expect(vi.mocked(permohonanService.previewOnBehalf)).not.toHaveBeenCalled();
    });

    it("waits while the body is null, then previews the body", async () => {
        const { wrapper } = setup(user([PERMISSIONS.permohonan.createOnbehalf]));
        const { rerender } = renderHook(({ body }) => usePermohonanPreviewOnBehalf(body), {
            wrapper,
            initialProps: { body: null as RequestPermohonanPreviewOnBehalfDTO | null },
        });
        expect(vi.mocked(permohonanService.previewOnBehalf)).not.toHaveBeenCalled();
        vi.mocked(permohonanService.previewOnBehalf).mockResolvedValue({ units: 2 } as never);
        rerender({ body: BODY });
        await waitFor(() => expect(vi.mocked(permohonanService.previewOnBehalf).mock.calls).toEqual([[BODY]]));
    });
});

describe("permohonanQueries.previewOnBehalf", () => {
    it("keys by account and an opaque id of the body under the feature root, and never retries or stays stale", () => {
        const options = permohonanQueries.previewOnBehalf("u1", BODY);
        expect(options.queryKey.slice(0, 3)).toEqual(["permohonan", "u1", "preview-onbehalf"]);
        expect(JSON.stringify(options.queryKey)).not.toContain(BODY.employee_id);
        expect(permohonanQueries.previewOnBehalf("u1", BODY).queryKey).toEqual(options.queryKey);
        // The id follows the input: another employee or another date gives another key (tofe-r1-s60-F1).
        expect(permohonanQueries.previewOnBehalf("u1", { ...BODY, employee_id: "22222222-2222-4222-8222-222222222222" }).queryKey).not.toEqual(options.queryKey);
        expect(permohonanQueries.previewOnBehalf("u1", { ...BODY, work_date: "2027-02-02" }).queryKey).not.toEqual(options.queryKey);
        expect(JSON.stringify(options.queryKey)).not.toContain(BODY.work_date);
        expect(options.staleTime).toBe(0);
        expect(options.retry).toBe(false);
    });
});
