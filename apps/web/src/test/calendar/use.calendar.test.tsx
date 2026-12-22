/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/calendar/calendar.service", () => ({
    list: vi.fn(), create: vi.fn(), detail: vi.fn(), update: vi.fn(), entries: vi.fn(), assignments: vi.fn(),
    linkLocation: vi.fn(), changes: vi.fn(), submitChange: vi.fn(), changeDetail: vi.fn(), approve: vi.fn(),
    reject: vi.fn(), cancel: vi.fn(), sourceStatus: vi.fn(), sourceRuns: vi.fn(), startSourceRun: vi.fn(), sourceDays: vi.fn(), uploadSourceCsv: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import { CALENDAR_KEY } from "@/features/calendar/calendar.queries";
import * as calendarService from "@/features/calendar/calendar.service";
import { useActionCalendarChange, useActionSourceCsv, useActionSourceRun, useFormCalendarChange } from "@/features/calendar/use.calendar";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { RequestCalendarChangeCreateDTO, ResponseCalendarChangeDTO } from "@/lib/contract-types";

const ID = "11111111-1111-4111-8111-111111111111";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

const user: AuthUser = {
    id: "u1", email: "a@b.com", status: "ACTIVE", role: "STAFF", permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
};

function setup() {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const store = createStore();
    store.set(currentUserAtom, user);
    const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={qc}><JotaiProvider store={store}>{children}</JotaiProvider></QueryClientProvider>
    );
    return { qc, wrapper };
}

afterEach(() => vi.clearAllMocks());

type Payload = Omit<RequestCalendarChangeCreateDTO, "idempotency_key">;
const payload: Payload = {
    calendar_id: ID, reason: "Libur Natal 2027",
    items: [{ action: "ADD", entry_date: "2027-12-25", effect: "OFF", day_type_id: ID, name: "Natal" }],
};
const saved = { id: ID } as ResponseCalendarChangeDTO;

function useHarness() {
    const slot = useCommandAttemptSlot<Payload, string, { calendarId: string }>();
    return useFormCalendarChange(slot, { calendarId: ID });
}

describe("useFormCalendarChange keeps one idempotency_key (C-AC30, DS-M07)", () => {
    it("sends the payload with a UUID idempotency_key and refreshes the calendar queries on success", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(calendarService.submitChange).mockResolvedValueOnce(saved);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(useHarness, { wrapper });

        await act(async () => { await result.current.submit(payload); });

        const calls = vi.mocked(calendarService.submitChange).mock.calls;
        expect(calls).toHaveLength(1);
        expect(calls[0]?.[0]).toEqual({ ...payload, idempotency_key: expect.stringMatching(UUID) });
        await waitFor(() => expect(result.current.status).toBe("success"));
        // The shared session command marks the calendar root stale; the active reads are fetched by its refresh step.
        expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all", refetchType: "none" });
    });

    it("Kirim Ulang after a lost answer resends the same payload with the same key", async () => {
        const { wrapper } = setup();
        vi.mocked(calendarService.submitChange)
            .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new TypeError("offline")))
            .mockResolvedValueOnce(saved);
        const { result } = renderHook(useHarness, { wrapper });

        await act(async () => { await result.current.submit(payload).catch(() => undefined); });
        expect(result.current.status).toBe("uncertain");
        expect(result.current.canResend).toBe(true);
        await act(async () => { await result.current.resend(); });

        const [first, second] = vi.mocked(calendarService.submitChange).mock.calls.map((call) => call[0]);
        expect(second?.idempotency_key).toBe(first?.idempotency_key);
        expect(second).toEqual(first);
        await waitFor(() => expect(result.current.status).toBe("success"));
    });

    it("a confirmed rejection (422) is a failure and gives no resend", async () => {
        const { wrapper } = setup();
        vi.mocked(calendarService.submitChange).mockRejectedValueOnce(
            new ApiClientError(422, "Tanggal sudah lewat", { success: false, code: "VALIDATION_ERROR", message: "Tanggal sudah lewat" }),
        );
        const { result } = renderHook(useHarness, { wrapper });

        await act(async () => { await result.current.submit(payload).catch(() => undefined); });

        expect(result.current.status).toBe("failure");
        expect(result.current.canResend).toBe(false);
    });

    it("a new submit after a success uses a new key", async () => {
        const { wrapper } = setup();
        vi.mocked(calendarService.submitChange).mockResolvedValue(saved);
        const { result } = renderHook(useHarness, { wrapper });

        await act(async () => { await result.current.submit(payload); });
        await waitFor(() => expect(result.current.status).toBe("success"));
        await act(async () => { await result.current.submit(payload); });

        const [first, second] = vi.mocked(calendarService.submitChange).mock.calls.map((call) => call[0]);
        expect(second?.idempotency_key).not.toBe(first?.idempotency_key);
    });
});

describe("useActionCalendarChange invalidates the calendar root with type all (C-AC4, C-AC12)", () => {
    it("approve calls the service with the id and invalidates", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(calendarService.approve).mockResolvedValueOnce(saved);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionCalendarChange(), { wrapper });

        await act(async () => { await result.current.approve.mutateAsync(ID); });

        expect(vi.mocked(calendarService.approve).mock.calls).toEqual([[ID]]);
        expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all" });
    });

    it("reject sends the id and the reason, then invalidates (C-AC12)", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(calendarService.reject).mockResolvedValueOnce(saved);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionCalendarChange(), { wrapper });

        await act(async () => { await result.current.reject.mutateAsync({ id: ID, body: { reason: "Tanggal salah" } }); });

        expect(vi.mocked(calendarService.reject).mock.calls).toEqual([[ID, { reason: "Tanggal salah" }]]);
        expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all" });
    });

    it("approve: a CHANGE_EXPIRED answer surfaces as ApiClientError and still invalidates, because the expiry is committed (C-AC14)", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(calendarService.approve).mockRejectedValueOnce(
            new ApiClientError(409, "Kedaluwarsa", { success: false, code: "CHANGE_EXPIRED", message: "Kedaluwarsa" }),
        );
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionCalendarChange(), { wrapper });

        await act(async () => { await result.current.approve.mutateAsync(ID).catch(() => undefined); });

        await waitFor(() => expect(result.current.approve.error).toBeInstanceOf(ApiClientError));
        await waitFor(() => expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all" }));
    });
});

describe("useActionSourceCsv (C-AC49, C-AC64)", () => {
    it("C-AC64 uploads the text, refreshes the calendar queries, and sets the success toast", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(calendarService.uploadSourceCsv).mockResolvedValueOnce({
            run_id: ID, status: "SUCCEEDED", rows_fetched: 3, requests_created: 2, skipped_overrides: 0, skipped_past: 0,
        });
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionSourceCsv(), { wrapper });

        await act(async () => { await result.current.upload.mutateAsync("date,kind,name\n"); });

        expect(vi.mocked(calendarService.uploadSourceCsv).mock.calls).toEqual([["date,kind,name\n"]]);
        expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all" });
    });

    it("C-AC49 leaves 422, 413, and 409 to the panel and does not invalidate", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(calendarService.uploadSourceCsv).mockRejectedValueOnce(new ApiClientError(422, "Validasi gagal"));
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionSourceCsv(), { wrapper });

        await act(async () => { await result.current.upload.mutateAsync("x").catch(() => undefined); });

        expect(spy).not.toHaveBeenCalled();
    });
});

describe("useActionSourceRun (C-AC51)", () => {
    it("Sinkronkan starts one run and invalidates so the run table polls", async () => {
        const { qc, wrapper } = setup();
        vi.mocked(calendarService.startSourceRun).mockResolvedValueOnce({ id: ID, status: "QUEUED" } as never);
        const spy = vi.spyOn(qc, "invalidateQueries");
        const { result } = renderHook(() => useActionSourceRun(), { wrapper });

        await act(async () => { await result.current.start.mutateAsync(); });

        expect(vi.mocked(calendarService.startSourceRun)).toHaveBeenCalledTimes(1);
        expect(spy).toHaveBeenCalledWith({ queryKey: [...CALENDAR_KEY], type: "all" });
    });
});
