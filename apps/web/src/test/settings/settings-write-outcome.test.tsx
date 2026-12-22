/** @vitest-environment jsdom */
// FQ08: every Settings write hook that uses the outcome layer (FS12) on the five required paths.
import { QueryClient, QueryClientProvider, QueryObserver, onlineManager } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { MASTER_DATA_DEPENDENTS, SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { CHANGE_ID, changeDetail, userWith } from "./approval-fixtures";

vi.mock("@/features/settings/parameter/parameter.service", () => ({
    list: vi.fn(),
    detail: vi.fn(),
    listVersions: vi.fn(),
    listHistory: vi.fn(),
    impact: vi.fn(),
    createVersion: vi.fn(),
    updateVersion: vi.fn(),
    cancelVersion: vi.fn(),
}));
vi.mock("@/features/settings/approval/approval.service", () => ({ list: vi.fn(), detail: vi.fn(), approve: vi.fn(), reject: vi.fn() }));
vi.mock("@/features/settings/workflow/workflow.service", () => ({ list: vi.fn(), detail: vi.fn(), listVersions: vi.fn(), versionDetail: vi.fn(), createVersion: vi.fn() }));
vi.mock("@/features/settings/template/template.service", () => ({ list: vi.fn(), detail: vi.fn(), listVersions: vi.fn(), createVersion: vi.fn() }));
vi.mock("@/features/settings/master-data/master-data.service", () => ({
    createCompany: vi.fn(), updateCompany: vi.fn(), createLocation: vi.fn(), updateLocation: vi.fn(), createItem: vi.fn(), updateItem: vi.fn(),
}));

import * as approvalService from "@/features/settings/approval/approval.service";
import * as workflowService from "@/features/settings/workflow/workflow.service";
import * as templateService from "@/features/settings/template/template.service";
import * as masterDataService from "@/features/settings/master-data/master-data.service";
import { useFormMasterData, useMasterDataSlot } from "@/features/settings/master-data/use.master-data";
import { useFormWorkflowVersion, useWorkflowVersionSlot } from "@/features/settings/workflow/use.workflow";
import { useFormTemplateVersion, useTemplateVersionSlot } from "@/features/settings/template/use.template";
import { useActionApprove, useActionReject, useApprovalDecisionSlot } from "@/features/settings/approval/use.approval";
import * as parameterService from "@/features/settings/parameter/parameter.service";
import {
    useActionParameterVersion,
    useCancelVersionSlot,
    useFormParameterVersion,
    useParameterVersionSlot,
} from "@/features/settings/parameter/use.parameter";

const VERSION_ID = "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f";
const VERSION_BODY = {
    scope_level: "global" as const,
    value: 8,
    effective_from: "2027-04-01",
    reason: "Menyesuaikan",
};

interface Command {
    submit: (payload: never) => Promise<{ sent: boolean }>;
    resend: () => Promise<{ sent: boolean }>;
    checkData: () => Promise<boolean>;
    settle: () => boolean;
    status: string;
    canResend: boolean;
    isSaving: boolean;
    attempt: unknown;
}

interface Case {
    name: string;
    service: () => ReturnType<typeof vi.fn>;
    /** Where the idempotency key sits in the service arguments. */
    bodyAt: number;
    /** The write has no `idempotency_key` (a PATCH): the outcome layer still holds its attempt. */
    keyless?: boolean;
    useCommand: () => Command;
    payload: unknown;
    otherPayload: unknown;
    reply: unknown;
    postReplay: readonly string[];
}

const CASES: Case[] = [
    {
        name: "version create",
        service: () => vi.mocked(parameterService.createVersion) as never,
        bodyAt: 1,
        useCommand: () => useFormParameterVersion(useParameterVersionSlot()) as unknown as Command,
        payload: { key: "test.max_items", body: VERSION_BODY },
        otherPayload: { key: "test.max_items", body: { ...VERSION_BODY, value: 9 } },
        reply: { id: VERSION_ID },
        postReplay: [],
    },
    {
        name: "version update",
        service: () => vi.mocked(parameterService.updateVersion) as never,
        bodyAt: 2,
        useCommand: () => useFormParameterVersion(useParameterVersionSlot()) as unknown as Command,
        payload: { key: "test.max_items", versionId: VERSION_ID, body: VERSION_BODY },
        otherPayload: { key: "test.max_items", versionId: VERSION_ID, body: { ...VERSION_BODY, value: 9 } },
        reply: { id: VERSION_ID },
        postReplay: [],
    },
    {
        name: "version cancel",
        service: () => vi.mocked(parameterService.cancelVersion) as never,
        bodyAt: 2,
        useCommand: () => useActionParameterVersion(useCancelVersionSlot(), VERSION_ID) as unknown as Command,
        payload: { key: "test.max_items", versionId: VERSION_ID, body: { reason: "Salah tanggal" } },
        otherPayload: { key: "test.max_items", versionId: VERSION_ID, body: { reason: "Alasan lain" } },
        reply: { id: VERSION_ID },
        postReplay: [],
    },
    {
        name: "workflow create",
        service: () => vi.mocked(workflowService.createVersion) as never,
        bodyAt: 1,
        useCommand: () => useFormWorkflowVersion(useWorkflowVersionSlot()) as unknown as Command,
        payload: { key: "leave.request", body: { company_id: null, effective_from: "2027-01-01", reason: "Ubah", steps: [] } },
        otherPayload: { key: "leave.request", body: { company_id: null, effective_from: "2027-01-01", reason: "Lain", steps: [] } },
        reply: { id: CHANGE_ID, target_type: "workflow" },
        postReplay: [],
    },
    {
        name: "template create",
        service: () => vi.mocked(templateService.createVersion) as never,
        bodyAt: 1,
        useCommand: () => useFormTemplateVersion(useTemplateVersionSlot()) as unknown as Command,
        payload: { key: "welcome.mail", body: { title: "Judul", body: "Isi", effective_from: "2027-01-01", reason: "Ubah" } },
        otherPayload: { key: "welcome.mail", body: { title: "Lain", body: "Isi", effective_from: "2027-01-01", reason: "Ubah" } },
        reply: { id: CHANGE_ID, target_type: "template" },
        postReplay: [],
    },
    {
        name: "company create",
        service: () => vi.mocked(masterDataService.createCompany) as never,
        bodyAt: 0,
        useCommand: () => useFormMasterData(useMasterDataSlot(), "companies:new") as unknown as Command,
        payload: { op: "company-create", body: { code: "C1", legal_name: "Perusahaan" } },
        otherPayload: { op: "company-create", body: { code: "C2", legal_name: "Perusahaan" } },
        reply: { id: CHANGE_ID },
        postReplay: [],
    },
    {
        name: "company update",
        service: () => vi.mocked(masterDataService.updateCompany) as never,
        bodyAt: 1,
        keyless: true,
        useCommand: () => useFormMasterData(useMasterDataSlot(), `companies:${CHANGE_ID}`) as unknown as Command,
        payload: { op: "company-update", id: CHANGE_ID, body: { legal_name: "Baru" } },
        otherPayload: { op: "company-update", id: CHANGE_ID, body: { legal_name: "Lain" } },
        reply: { id: CHANGE_ID },
        postReplay: [],
    },
    {
        name: "location create",
        service: () => vi.mocked(masterDataService.createLocation) as never,
        bodyAt: 0,
        useCommand: () => useFormMasterData(useMasterDataSlot(), "locations:new") as unknown as Command,
        payload: { op: "location-create", body: { company_id: CHANGE_ID, code: "L1", name: "Kantor", location_type_id: CHANGE_ID, time_zone: "Asia/Jakarta" } },
        otherPayload: { op: "location-create", body: { company_id: CHANGE_ID, code: "L2", name: "Kantor", location_type_id: CHANGE_ID, time_zone: "Asia/Jakarta" } },
        reply: { id: CHANGE_ID },
        postReplay: [],
    },
    {
        name: "location update",
        service: () => vi.mocked(masterDataService.updateLocation) as never,
        bodyAt: 1,
        keyless: true,
        useCommand: () => useFormMasterData(useMasterDataSlot(), `locations:${CHANGE_ID}`) as unknown as Command,
        payload: { op: "location-update", id: CHANGE_ID, body: { name: "Baru" } },
        otherPayload: { op: "location-update", id: CHANGE_ID, body: { name: "Lain" } },
        reply: { id: CHANGE_ID },
        postReplay: [],
    },
    {
        name: "reference item create",
        service: () => vi.mocked(masterDataService.createItem) as never,
        bodyAt: 1,
        useCommand: () => useFormMasterData(useMasterDataSlot(), "employee-types:new") as unknown as Command,
        payload: { op: "item-create", kind: "employee_type", body: { code: "PKWT", name: "Kontrak", sort_order: 1 } },
        otherPayload: { op: "item-create", kind: "employee_type", body: { code: "PKWTT", name: "Kontrak", sort_order: 1 } },
        reply: { id: CHANGE_ID },
        postReplay: [],
    },
    {
        name: "reference item update",
        service: () => vi.mocked(masterDataService.updateItem) as never,
        bodyAt: 2,
        keyless: true,
        useCommand: () => useFormMasterData(useMasterDataSlot(), `employee-types:${CHANGE_ID}`) as unknown as Command,
        payload: { op: "item-update", kind: "employee_type", id: CHANGE_ID, body: { name: "Baru", sort_order: 2 } },
        otherPayload: { op: "item-update", kind: "employee_type", id: CHANGE_ID, body: { name: "Lain", sort_order: 2 } },
        reply: { id: CHANGE_ID },
        postReplay: [],
    },
    {
        name: "approve",
        service: () => vi.mocked(approvalService.approve) as never,
        bodyAt: 1,
        useCommand: () => useActionApprove(useApprovalDecisionSlot(), CHANGE_ID) as unknown as Command,
        payload: { kind: "approve", changeId: CHANGE_ID, body: { password: "rahasia" } },
        otherPayload: { kind: "approve", changeId: CHANGE_ID, body: { password: "rahasia", note: "Lain" } },
        reply: changeDetail({ status: "approved" }),
        postReplay: ["CHANGE_EXPIRED"],
    },
    {
        name: "reject",
        service: () => vi.mocked(approvalService.reject) as never,
        bodyAt: 1,
        useCommand: () => useActionReject(useApprovalDecisionSlot(), CHANGE_ID) as unknown as Command,
        payload: { kind: "reject", changeId: CHANGE_ID, body: { note: "Tidak sesuai" } },
        otherPayload: { kind: "reject", changeId: CHANGE_ID, body: { note: "Alasan lain" } },
        reply: changeDetail({ status: "rejected" }),
        postReplay: ["CHANGE_EXPIRED"],
    },
];

const DEPENDENT_ROOTS: Record<string, readonly (readonly string[])[]> = {
    "version create": [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval],
    "version update": [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval],
    "version cancel": [SETTINGS_KEYS.parameter, SETTINGS_KEYS.approval],
    "company create": MASTER_DATA_DEPENDENTS,
    "company update": MASTER_DATA_DEPENDENTS,
    "location create": MASTER_DATA_DEPENDENTS,
    "location update": MASTER_DATA_DEPENDENTS,
    "reference item create": MASTER_DATA_DEPENDENTS,
    "reference item update": MASTER_DATA_DEPENDENTS,
    "workflow create": [SETTINGS_KEYS.workflow, SETTINGS_KEYS.approval],
    "template create": [SETTINGS_KEYS.template, SETTINGS_KEYS.approval],
    approve: [SETTINGS_KEYS.approval, SETTINGS_KEYS.parameter, SETTINGS_KEYS.workflow, SETTINGS_KEYS.template],
    reject: [SETTINGS_KEYS.approval],
};

const LOST = () => new ApiOutcomeUnknownError("network", new Error("offline"));
const failure = (status: number, code: string, details?: unknown) =>
    new ApiClientError(status, "Gagal", { code, ...(details ? { details } : {}) });

function setup(useCommand: () => Command, accountId = "acc-a") {
    const store = createStore();
    store.set(currentUserAtom, userWith([], accountId));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { store, qc, ...renderHook(useCommand, { wrapper }) };
}

// A reset drops the unused once-values of an earlier test too.
beforeEach(() => vi.resetAllMocks());
afterEach(() => onlineManager.setOnline(true));

describe.each(CASES)("$name write (FQ08)", (testCase) => {
    it("unlocks the form after a server rejection", async () => {
        testCase.service().mockRejectedValueOnce(failure(422, "VALIDATION_ERROR", [{ path: "reason", message: "Wajib" }]));
        const { result } = setup(testCase.useCommand);

        await act(async () => {
            await expect(result.current.submit(testCase.payload as never)).rejects.toBeInstanceOf(ApiClientError);
        });

        expect(result.current.status).toBe("failure");
        expect(result.current.canResend).toBe(false);
    });

    it("sends the same key and payload on Kirim Ulang after a lost answer, and returns the replay", async () => {
        const service = testCase.service();
        service.mockRejectedValueOnce(LOST()).mockResolvedValueOnce(testCase.reply);
        const { result } = setup(testCase.useCommand);

        await act(async () => {
            await expect(result.current.submit(testCase.payload as never)).rejects.toBeInstanceOf(ApiOutcomeUnknownError);
        });
        expect(result.current.status).toBe("uncertain");
        expect(result.current.canResend).toBe(true);

        await act(async () => {
            expect((await result.current.resend()).sent).toBe(true);
        });

        expect(service).toHaveBeenCalledTimes(2);
        const [first, second] = service.mock.calls;
        expect(second).toEqual(first);
        if (testCase.keyless) {
            expect(JSON.stringify(first)).not.toContain("idempotency_key");
        } else {
            const key = (first[testCase.bodyAt] as { idempotency_key: string }).idempotency_key;
            expect(key).toMatch(/^[0-9a-f-]{36}$/);
        }
        expect(result.current.status).toBe("success");
    });

    it.each([
        ["429", failure(429, "TOO_MANY_REQUESTS")],
        ["generic 422", failure(422, "VALIDATION_ERROR")],
    ])("keeps the uncertain state after a resend rejected with %s", async (_label, rejection) => {
        const service = testCase.service();
        service.mockRejectedValueOnce(LOST()).mockRejectedValueOnce(rejection);
        const { result } = setup(testCase.useCommand);
        await act(async () => {
            await result.current.submit(testCase.payload as never).catch(() => undefined);
        });

        await act(async () => {
            await result.current.resend().catch(() => undefined);
        });

        expect(result.current.status).toBe("uncertain");
        await act(async () => {
            expect((await result.current.submit(testCase.otherPayload as never)).sent).toBe(false);
        });
        expect(service).toHaveBeenCalledTimes(2);
    });

    it("sends nothing when the identity changed before the resend", async () => {
        const service = testCase.service();
        service.mockRejectedValueOnce(LOST());
        const { result, store } = setup(testCase.useCommand);
        await act(async () => {
            await result.current.submit(testCase.payload as never).catch(() => undefined);
        });

        act(() => store.set(currentUserAtom, userWith([], "acc-b")));
        await act(async () => {
            await result.current.resend().catch(() => undefined);
        });

        expect(service).toHaveBeenCalledTimes(1);
    });

    it("sends nothing when the identity changes while a resend waits offline", async () => {
        const service = testCase.service();
        service.mockRejectedValueOnce(LOST());
        const { result, store } = setup(testCase.useCommand);
        await act(async () => {
            await result.current.submit(testCase.payload as never).catch(() => undefined);
        });

        onlineManager.setOnline(false);
        let resend: Promise<unknown> | undefined;
        await act(async () => {
            resend = result.current.resend();
            await Promise.resolve();
        });
        act(() => store.set(currentUserAtom, userWith([], "acc-b")));
        onlineManager.setOnline(true);
        await act(async () => {
            await resend?.catch(() => undefined);
        });

        expect(service).toHaveBeenCalledTimes(1);
    });

    it("keeps the success and shows the saved-but-stale notice when the refresh stays paused", async () => {
        testCase.service().mockImplementationOnce(async () => {
            // The answer arrives, then the network goes: the refetch of the active read pauses.
            onlineManager.setOnline(false);
            return testCase.reply;
        });
        const { result, qc, store } = setup(testCase.useCommand);
        const rootKey = DEPENDENT_ROOTS[testCase.name]![0]!;
        const queryKey = [...rootKey, "acc-a", "list"];
        const observer = new QueryObserver(qc, { queryKey, queryFn: async () => "old" });
        const unsubscribe = observer.subscribe(() => undefined);
        await waitFor(() => expect(observer.getCurrentResult().data).toBe("old"));

        await act(async () => {
            expect((await result.current.submit(testCase.payload as never)).sent).toBe(true);
        });

        await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
        expect(qc.getQueryState(queryKey)?.fetchStatus).toBe("paused");
        expect(store.get(errorAtom).message).toBeFalsy();
        expect(store.get(notificationAtom).message).toMatch(/Tersimpan, tetapi data terbaru gagal dimuat/);
        unsubscribe();
    });

    it("keeps the success and shows the saved-but-stale notice when the refresh fails", async () => {
        testCase.service().mockResolvedValueOnce(testCase.reply);
        const { result, qc, store } = setup(testCase.useCommand);
        const rootKey = DEPENDENT_ROOTS[testCase.name]![0]!;
        let fail = false;
        // A mounted read: its observer makes the query active, so the refresh targets it.
        const observer = new QueryObserver(qc, {
            queryKey: [...rootKey, "acc-a", "list"],
            queryFn: async () => {
                if (fail) throw new Error("read failed");
                return "old";
            },
        });
        const unsubscribe = observer.subscribe(() => undefined);
        await waitFor(() => expect(observer.getCurrentResult().data).toBe("old"));
        fail = true;

        await act(async () => {
            expect((await result.current.submit(testCase.payload as never)).sent).toBe(true);
        });

        await waitFor(() => expect(result.current.status).toBe("refresh-failed"));
        expect(store.get(errorAtom).message).toBeFalsy();
        expect(store.get(notificationAtom).message).toMatch(/Tersimpan, tetapi data terbaru gagal dimuat/);
        unsubscribe();
    });

    it("marks the dependent reads stale after the commit (type all, no fetch of its own)", async () => {
        testCase.service().mockResolvedValueOnce(testCase.reply);
        const { result, qc } = setup(testCase.useCommand);
        const invalidate = vi.spyOn(qc, "invalidateQueries");

        await act(async () => {
            await result.current.submit(testCase.payload as never);
        });

        for (const root of DEPENDENT_ROOTS[testCase.name] ?? []) {
            expect(invalidate).toHaveBeenCalledWith({ queryKey: root, type: "all", refetchType: "none" });
        }
    });

    it(testCase.postReplay.length > 0 ? "resolves a resend rejected with a post-replay code" : "keeps the uncertain state after a resend rejected with 409 CONFLICT", async () => {
        const service = testCase.service();
        const code = testCase.postReplay[0] ?? "CONFLICT";
        service.mockRejectedValueOnce(LOST()).mockRejectedValueOnce(failure(409, code));
        const { result } = setup(testCase.useCommand);
        await act(async () => {
            await result.current.submit(testCase.payload as never).catch(() => undefined);
        });
        await act(async () => {
            await result.current.resend().catch(() => undefined);
        });
        act(() => {
            result.current.settle();
        });

        // CONFLICT is also what a replay answers when the stored result left the scope: it proves nothing.
        expect(result.current.status).toBe(testCase.postReplay.length > 0 ? "failure" : "uncertain");
        expect(result.current.canResend).toBe(testCase.postReplay.length === 0);
    });
});

// A PATCH of master data has no `idempotency_key`: only the keyed writes have a key to keep or to renew.
describe.each(CASES.filter((testCase) => !testCase.keyless))("$name key (FS10)", (testCase) => {
    it("keeps one key through confirmed rejections, and renews it after a success and after IDEMPOTENCY_KEY_REUSED", async () => {
        const service = testCase.service();
        const keyOf = (call: number) => (service.mock.calls[call]?.[testCase.bodyAt] as { idempotency_key: string }).idempotency_key;
        service
            .mockRejectedValueOnce(failure(422, "VALIDATION_ERROR", [{ path: "reason", message: "Wajib" }]))
            .mockResolvedValueOnce(testCase.reply)
            .mockResolvedValueOnce(testCase.reply)
            .mockRejectedValueOnce(failure(409, "IDEMPOTENCY_KEY_REUSED"))
            .mockResolvedValueOnce(testCase.reply);
        const { result } = setup(testCase.useCommand);
        const send = async () => {
            await act(async () => {
                await result.current.submit(testCase.payload as never).catch(() => undefined);
                result.current.settle();
            });
        };

        await send(); // rejected: the slot goes, the key stays for the same payload
        await send(); // same payload, same key, success
        await send(); // after success: a new key
        await send(); // 409 IDEMPOTENCY_KEY_REUSED: the key is released
        await send(); // so the next send has a new key

        expect(keyOf(1)).toBe(keyOf(0));
        expect(keyOf(2)).not.toBe(keyOf(1));
        expect(keyOf(4)).not.toBe(keyOf(3));
    });
});
