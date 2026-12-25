/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { ApiOutcomeUnknownError } from "@/lib/api-error";

vi.mock("@/features/settings/parameter/parameter.service", () => ({
    listVersions: vi.fn(),
    createVersion: vi.fn(),
    updateVersion: vi.fn(),
    cancelVersion: vi.fn(),
    detail: vi.fn(),
}));

import * as parameterService from "@/features/settings/parameter/parameter.service";
import { useFormParameterVersion, useParameterVersionSlot } from "@/features/settings/parameter/use.parameter";
import { NAME_TIDY_KEY, toNameTidyBody } from "@/features/settings/name-tidy/name-tidy.form";
import { useNameTidySummary } from "@/features/settings/name-tidy/use.name-tidy";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";

const user: AuthUser = {
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
};

function setup() {
    const store = createStore();
    store.set(currentUserAtom, user);
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}>
            <JotaiProvider store={store}>{children}</JotaiProvider>
        </QueryClientProvider>
    );
    return { qc, wrapper };
}
afterEach(() => vi.resetAllMocks());

const page = (items: unknown[], total: number, take = 1) => ({ items, total, page: 1, take, query: {} }) as never;
const scheduled = (id: string, effective_from: string) => ({ id, parameter_key: NAME_TIDY_KEY, effective_from, status: "scheduled" });
const effective = (value: unknown) => ({ id: "v1", parameter_key: NAME_TIDY_KEY, value, effective_from: "2026-01-01", status: "effective" });

describe("useNameTidySummary (AC169, AC175)", () => {
    it("does not read when disabled", () => {
        const { wrapper } = setup();

        renderHook(() => useNameTidySummary(false), { wrapper });

        expect(parameterService.listVersions).not.toHaveBeenCalled();
    });

    it("reads the effective version of the global scope and the next version", async () => {
        vi.mocked(parameterService.listVersions)
            .mockResolvedValueOnce(page([effective({ fixed_words: ["bin"], short_capitals_max_letters: 3 })], 1))
            .mockResolvedValueOnce(page([scheduled("s1", "2026-12-30")], 1))
            .mockResolvedValueOnce(page([scheduled("s1", "2026-12-30")], 1, 100));
        const { wrapper } = setup();

        const { result } = renderHook(() => useNameTidySummary(true), { wrapper });

        await waitFor(() => expect(result.current.data).toBeDefined());
        // ntfe-r1 s5-F1: a scheduled version reaches `next` with its date.
        expect(result.current.data).toEqual({
            current: { fixed_words: ["bin"], short_capitals_max_letters: 3 },
            currentInvalid: false,
            next: { kind: "date", effective_from: "2026-12-30" },
        });
        expect(vi.mocked(parameterService.listVersions).mock.calls).toEqual([
            [NAME_TIDY_KEY, { scope_level: "global", status: "effective", page: 1, take: 1 }],
            [NAME_TIDY_KEY, { scope_level: "global", status: "scheduled", page: 1, take: 1 }],
            [NAME_TIDY_KEY, { scope_level: "global", status: "scheduled", page: 1, take: 100 }],
        ]);
    });

    it("marks an effective value that breaks the shape as invalid", async () => {
        vi.mocked(parameterService.listVersions)
            .mockResolvedValueOnce(page([effective({ fixed_words: "bin" })], 1))
            .mockResolvedValueOnce(page([], 0));
        const { wrapper } = setup();

        const { result } = renderHook(() => useNameTidySummary(true), { wrapper });

        await waitFor(() => expect(result.current.data).toBeDefined());
        expect(result.current.data).toMatchObject({ current: null, currentInvalid: true });
    });

    it("answers current null (no value yet) without the invalid flag", async () => {
        vi.mocked(parameterService.listVersions).mockResolvedValue(page([], 0));
        const { wrapper } = setup();

        const { result } = renderHook(() => useNameTidySummary(true), { wrapper });

        await waitFor(() => expect(result.current.data).toBeDefined());
        expect(result.current.data).toMatchObject({ current: null, currentInvalid: false });
    });
});

describe("the save of the page: useFormParameterVersion on name_tidy.rules", () => {
    const body = toNameTidyBody({ fixed_words: "bin", short_capitals_max_letters: "3", effective_from: "2026-12-30", reason: "Uji" });

    it("sends the global version with one idempotency key and invalidates the parameter keys", async () => {
        vi.mocked(parameterService.createVersion).mockResolvedValueOnce({ id: "v2", parameter_key: NAME_TIDY_KEY } as never);
        const { qc, wrapper } = setup();
        const { result } = renderHook(
            () => {
                const slot = useParameterVersionSlot();
                return useFormParameterVersion(slot);
            },
            { wrapper },
        );

        await act(async () => {
            expect((await result.current.submit({ key: NAME_TIDY_KEY, body })).sent).toBe(true);
        });

        const [key, sent] = vi.mocked(parameterService.createVersion).mock.calls[0] ?? [];
        expect(key).toBe(NAME_TIDY_KEY);
        expect(sent).toMatchObject({ ...body, idempotency_key: expect.any(String) });
        expect(qc.invalidateQueries).toHaveBeenCalledWith(expect.objectContaining({ queryKey: SETTINGS_KEYS.parameter }));
    });

    it("resends the same idempotency key after a lost answer (DS-M07, Kirim Ulang)", async () => {
        vi.mocked(parameterService.createVersion)
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
            .mockResolvedValueOnce({ id: "v2", parameter_key: NAME_TIDY_KEY } as never);
        const { wrapper } = setup();
        const { result } = renderHook(
            () => {
                const slot = useParameterVersionSlot();
                return useFormParameterVersion(slot);
            },
            { wrapper },
        );

        await act(async () => {
            await result.current.submit({ key: NAME_TIDY_KEY, body }).catch(() => undefined);
        });
        expect(result.current.uncertain).toBe(true);
        await act(async () => {
            expect((await result.current.resend()).sent).toBe(true);
        });

        const calls = vi.mocked(parameterService.createVersion).mock.calls;
        expect(calls).toHaveLength(2);
        expect(calls[1]).toEqual(calls[0]);
    });
});
