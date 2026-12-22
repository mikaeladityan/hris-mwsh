/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { notificationAtom } from "@/shared/store";

vi.mock("@/features/settings/parameter/parameter.service", () => ({
    createVersion: vi.fn(), updateVersion: vi.fn(), cancelVersion: vi.fn(),
}));
vi.mock("@/features/settings/workflow/workflow.service", () => ({ createVersion: vi.fn() }));
vi.mock("@/features/settings/template/template.service", () => ({ createVersion: vi.fn() }));
vi.mock("@/features/rbac/account/account.service", () => ({ replaceCompanies: vi.fn() }));

import * as parameterService from "@/features/settings/parameter/parameter.service";
import * as workflowService from "@/features/settings/workflow/workflow.service";
import * as templateService from "@/features/settings/template/template.service";
import * as accountService from "@/features/rbac/account/account.service";
import {
    useActionParameterVersion,
    useCancelVersionSlot,
    useFormParameterVersion,
    useParameterVersionSlot,
} from "@/features/settings/parameter/use.parameter";
import { useFormWorkflowVersion, useWorkflowVersionSlot } from "@/features/settings/workflow/use.workflow";
import { useFormTemplateVersion, useTemplateVersionSlot } from "@/features/settings/template/use.template";
import { useCompanyAccessSlot, useFormAccountCompanies } from "@/features/rbac/account/use.account";

// Success toast texts of `docs/modules/settings/ui.md` → States (DS-W03), security review F4.
const ID = "11111111-1111-4111-8111-111111111111";
const VERSION = { id: ID, scope: { level: "global" } };
const CHANGE = { id: ID, target_type: "parameter" };

function setup<T>(hook: () => T) {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { store, ...renderHook(hook, { wrapper }) };
}

const body = { scope_level: "global", scope_id: null, value: 1, effective_from: "2027-01-01", reason: "x" } as never;

afterEach(() => vi.clearAllMocks());

describe("parameter version toasts", () => {
    const useVersionWrite = () => useFormParameterVersion(useParameterVersionSlot());
    const useCancelWrite = () => useActionParameterVersion(useCancelVersionSlot(), ID);

    it("says Versi dijadwalkan after a create", async () => {
        vi.mocked(parameterService.createVersion).mockResolvedValue(VERSION as never);
        const { store, result } = setup(useVersionWrite);
        await act(() => result.current.submit({ key: "k", body }));
        expect(store.get(notificationAtom).message).toBe("Versi dijadwalkan");
    });

    it("says Versi dikoreksi after a correction", async () => {
        vi.mocked(parameterService.updateVersion).mockResolvedValue(VERSION as never);
        const { store, result } = setup(useVersionWrite);
        await act(() => result.current.submit({ key: "k", versionId: ID, body }));
        expect(store.get(notificationAtom).message).toBe("Versi dikoreksi");
    });

    it("says Perubahan diajukan when a sensitive entry starts a pending change", async () => {
        vi.mocked(parameterService.createVersion).mockResolvedValue(CHANGE as never);
        const { store, result } = setup(useVersionWrite);
        await act(() => result.current.submit({ key: "k", body }));
        expect(store.get(notificationAtom).message).toBe("Perubahan diajukan");
    });

    it("says Versi dibatalkan for a cancel, and Perubahan diajukan for a pending cancel", async () => {
        vi.mocked(parameterService.cancelVersion).mockResolvedValueOnce(VERSION as never).mockResolvedValueOnce(CHANGE as never);
        const { store, result } = setup(useCancelWrite);
        await act(() => result.current.submit({ key: "k", versionId: ID, body: { reason: "a" } }));
        expect(store.get(notificationAtom).message).toBe("Versi dibatalkan");
        await act(() => result.current.submit({ key: "k", versionId: ID, body: { reason: "b" } }));
        expect(store.get(notificationAtom).message).toBe("Perubahan diajukan");
    });
});

describe("workflow, template, and company access toasts", () => {
    it("says Perubahan diajukan after a workflow version", async () => {
        vi.mocked(workflowService.createVersion).mockResolvedValue(CHANGE as never);
        const { store, result } = setup(() => useFormWorkflowVersion(useWorkflowVersionSlot()));
        await act(() => result.current.submit({ key: "k", body: {} as never }));
        expect(store.get(notificationAtom).message).toBe("Perubahan diajukan");
    });

    it("says Perubahan diajukan after a template version", async () => {
        vi.mocked(templateService.createVersion).mockResolvedValue(CHANGE as never);
        const { store, result } = setup(() => useFormTemplateVersion(useTemplateVersionSlot()));
        await act(() => result.current.submit({ key: "k", body: {} as never }));
        expect(store.get(notificationAtom).message).toBe("Perubahan diajukan");
    });

    it("says Akses perusahaan disimpan without a final period", async () => {
        vi.mocked(accountService.replaceCompanies).mockResolvedValue({ company_ids: [], has_all_companies: false, companies: [] });
        const { store, result } = setup(() => useFormAccountCompanies(useCompanyAccessSlot(), ID));
        await act(() => result.current.submit({ id: ID, company_ids: [] }));
        expect(store.get(notificationAtom).message).toBe("Akses perusahaan disimpan");
    });
});
