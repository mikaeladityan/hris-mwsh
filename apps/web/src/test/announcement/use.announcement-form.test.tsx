/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

vi.mock("@/features/announcement/announcement.service", () => ({
  create: vi.fn(),
  updateVersion: vi.fn(),
  deleteVersion: vi.fn(),
  createCorrection: vi.fn(),
  cancelSchedule: vi.fn(),
  publish: vi.fn(),
  schedule: vi.fn(),
  expire: vi.fn(),
  archive: vi.fn(),
}));

import { currentUserAtom } from "@/features/auth/auth.store";
import { ANNOUNCEMENT_KEY } from "@/features/announcement/announcement.queries";
import * as announcementService from "@/features/announcement/announcement.service";
import {
  useActionAnnouncement,
  useArchiveSlot,
  useExpireSlot,
  useFormAnnouncementArchive,
  useFormAnnouncementCreate,
  useFormAnnouncementExpire,
  useFormAnnouncementPublish,
  useFormAnnouncementSchedule,
  useFormAnnouncementUpdate,
  usePublishSlot,
  useScheduleSlot,
} from "@/features/announcement/use.announcement-form";
import { PERMISSIONS } from "@/shared/permissions";

const ID = "11111111-1111-4111-8111-111111111111";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function makeWrapper(permissions: string[]) {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "actor",
    email: "hr@example.test",
    status: "ACTIVE",
    role: "hr",
    permissions,
    is_system: false,
    profile: { first_name: "HR", last_name: null, photo: null },
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  const invalidate = vi.spyOn(qc, "invalidateQueries");
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Provider store={store}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </Provider>
  );
  return { store, qc, invalidate, wrapper };
}

afterEach(() => vi.resetAllMocks());

const draft = {
  title: "Libur",
  body: "Halo **tim**",
  ack_required: false,
  audience_mode: "filters",
  all_companies: true,
} as const;

describe("useFormAnnouncementCreate and Update (AC1, AC2)", () => {
  it("create sends the body, toasts, and invalidates the root with type all", async () => {
    vi.mocked(announcementService.create).mockResolvedValueOnce({ id: ID } as never);
    const { wrapper, invalidate, store } = makeWrapper([PERMISSIONS.announcement.manage]);
    const { result } = renderHook(() => useFormAnnouncementCreate(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ ...draft });
    });
    expect(vi.mocked(announcementService.create).mock.calls).toEqual([[{ ...draft }]]);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ANNOUNCEMENT_KEY, type: "all" });
    expect(store.get(notificationAtom).title).toBe("Buat Pengumuman");
  });

  it("create keeps a 422 with field details for the form and sets no toast (AC2, AC52)", async () => {
    const error = new ApiClientError(422, "Validasi gagal", { code: "VALIDATION_ERROR", details: [{ path: "body", message: "x" }] });
    vi.mocked(announcementService.create).mockRejectedValueOnce(error);
    const { wrapper, store } = makeWrapper([PERMISSIONS.announcement.manage]);
    const { result } = renderHook(() => useFormAnnouncementCreate(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ ...draft }).catch(() => undefined);
    });
    await waitFor(() => expect(result.current.error).toBe(error));
    expect(store.get(errorAtom).message).not.toBe("Validasi gagal");
  });

  it("create and update keep a 404 for the audience field note and set no toast (AC12, AC46)", async () => {
    vi.mocked(announcementService.create).mockRejectedValueOnce(new ApiClientError(404, "Tidak ditemukan", { code: "NOT_FOUND" }));
    vi.mocked(announcementService.updateVersion).mockRejectedValueOnce(new ApiClientError(404, "Tidak ditemukan", { code: "NOT_FOUND" }));
    const { wrapper, store } = makeWrapper([PERMISSIONS.announcement.manage]);
    const create = renderHook(() => useFormAnnouncementCreate(), { wrapper });
    const update = renderHook(() => useFormAnnouncementUpdate(), { wrapper });
    await act(async () => {
      await create.result.current.mutateAsync({ ...draft }).catch(() => undefined);
      await update.result.current.mutateAsync({ id: ID, number: 1, body: { title: "x" } }).catch(() => undefined);
    });
    await waitFor(() => expect(create.result.current.error?.status).toBe(404));
    expect(store.get(errorAtom).message).not.toBe("Tidak ditemukan");
  });

  it("create toasts an error without field details", async () => {
    vi.mocked(announcementService.create).mockRejectedValueOnce(new ApiClientError(422, "Audiens terlalu besar", { code: "AUDIENCE_TOO_LARGE" }));
    const { wrapper, store } = makeWrapper([PERMISSIONS.announcement.manage]);
    const { result } = renderHook(() => useFormAnnouncementCreate(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ ...draft }).catch(() => undefined);
    });
    await waitFor(() => expect(store.get(errorAtom).message).toBe("Audiens terlalu besar"));
  });

  it("update sends id, number, and the partial body, then invalidates", async () => {
    vi.mocked(announcementService.updateVersion).mockResolvedValueOnce({ number: 1 } as never);
    const { wrapper, invalidate } = makeWrapper([PERMISSIONS.announcement.manage]);
    const { result } = renderHook(() => useFormAnnouncementUpdate(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ id: ID, number: 1, body: { title: "Baru" } });
    });
    expect(vi.mocked(announcementService.updateVersion).mock.calls).toEqual([[ID, 1, { title: "Baru" }]]);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ANNOUNCEMENT_KEY, type: "all" });
  });
});

describe("useActionAnnouncement (AC5, AC20)", () => {
  it("deleteVersion, createCorrection, and cancelSchedule call the service and invalidate", async () => {
    vi.mocked(announcementService.deleteVersion).mockResolvedValueOnce(undefined);
    vi.mocked(announcementService.createCorrection).mockResolvedValueOnce({ number: 2 } as never);
    vi.mocked(announcementService.cancelSchedule).mockResolvedValueOnce({ number: 1 } as never);
    const { wrapper, invalidate } = makeWrapper([PERMISSIONS.announcement.manage, PERMISSIONS.announcement.publish]);
    const { result } = renderHook(() => useActionAnnouncement(), { wrapper });
    await act(async () => {
      await result.current.deleteVersion.mutateAsync({ id: ID, number: 1 });
      const correction = await result.current.createCorrection.mutateAsync(ID);
      expect(correction).toEqual({ number: 2 });
      await result.current.cancelSchedule.mutateAsync({ id: ID, number: 1 });
    });
    expect(vi.mocked(announcementService.deleteVersion).mock.calls).toEqual([[ID, 1]]);
    expect(vi.mocked(announcementService.createCorrection).mock.calls).toEqual([[ID]]);
    expect(vi.mocked(announcementService.cancelSchedule).mock.calls).toEqual([[ID, 1]]);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ANNOUNCEMENT_KEY, type: "all" });
  });

  it("a 409 NOT_DRAFT sets the error toast with the API message", async () => {
    vi.mocked(announcementService.deleteVersion).mockRejectedValueOnce(new ApiClientError(409, "Versi bukan draf", { code: "NOT_DRAFT" }));
    const { wrapper, store } = makeWrapper([PERMISSIONS.announcement.manage]);
    const { result } = renderHook(() => useActionAnnouncement(), { wrapper });
    await act(async () => {
      await result.current.deleteVersion.mutateAsync({ id: ID, number: 1 }).catch(() => undefined);
    });
    await waitFor(() => expect(store.get(errorAtom).message).toBe("Versi bukan draf"));
  });
});

describe("transition hooks with the outcome layer (AC19, AC20, AC22, FS10, FS12)", () => {
  it("publish sends a valid UUID idempotency_key and marks the announcement reads stale", async () => {
    vi.mocked(announcementService.publish).mockResolvedValueOnce({ number: 1 } as never);
    const { wrapper, invalidate, store } = makeWrapper([PERMISSIONS.announcement.publish]);
    const { result } = renderHook(() => useFormAnnouncementPublish(usePublishSlot(), ID, 1), { wrapper });
    await act(async () => {
      expect((await result.current.submit({})).sent).toBe(true);
    });
    const call = vi.mocked(announcementService.publish).mock.calls[0];
    expect(call?.[0]).toBe(ID);
    expect(call?.[1]).toBe(1);
    expect(call?.[2].idempotency_key).toMatch(UUID);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ANNOUNCEMENT_KEY, type: "all", refetchType: "none" });
    expect(store.get(notificationAtom).title).toBe("Terbitkan Pengumuman");
  });

  it("schedule sends publish_at with the key", async () => {
    vi.mocked(announcementService.schedule).mockResolvedValueOnce({ number: 1 } as never);
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.publish]);
    const { result } = renderHook(() => useFormAnnouncementSchedule(useScheduleSlot(), ID, 1), { wrapper });
    await act(async () => {
      await result.current.submit({ publish_at: "2027-01-05T08:00:00+07:00" });
    });
    const call = vi.mocked(announcementService.schedule).mock.calls[0];
    expect(call?.[2]).toMatchObject({ publish_at: "2027-01-05T08:00:00+07:00" });
    expect(call?.[2].idempotency_key).toMatch(UUID);
  });

  it("expire and archive send the key", async () => {
    vi.mocked(announcementService.expire).mockResolvedValueOnce({ number: 1 } as never);
    vi.mocked(announcementService.archive).mockResolvedValueOnce({ number: 1 } as never);
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.publish]);
    const expire = renderHook(() => useFormAnnouncementExpire(useExpireSlot(), ID, 1), { wrapper });
    const archive = renderHook(() => useFormAnnouncementArchive(useArchiveSlot(), ID, 1), { wrapper });
    await act(async () => {
      await expire.result.current.submit({});
      await archive.result.current.submit({});
    });
    expect(vi.mocked(announcementService.expire).mock.calls[0]?.[2].idempotency_key).toMatch(UUID);
    expect(vi.mocked(announcementService.archive).mock.calls[0]?.[2].idempotency_key).toMatch(UUID);
  });

  it("resends the same key and payload after a lost answer", async () => {
    vi.mocked(announcementService.publish)
      .mockRejectedValueOnce(new ApiOutcomeUnknownError("network", new Error("offline")))
      .mockResolvedValueOnce({ number: 1 } as never);
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.publish]);
    const { result } = renderHook(() => useFormAnnouncementPublish(usePublishSlot(), ID, 1), { wrapper });
    await act(async () => {
      await result.current.submit({}).catch(() => undefined);
    });
    expect(result.current.status).toBe("uncertain");
    await act(async () => {
      expect((await result.current.resend()).sent).toBe(true);
    });
    const calls = vi.mocked(announcementService.publish).mock.calls;
    expect(calls[1]).toEqual(calls[0]);
  });

  it("unlocks the form after a 409 INVALID_TRANSITION", async () => {
    vi.mocked(announcementService.publish).mockRejectedValueOnce(new ApiClientError(409, "Transisi tidak valid", { code: "INVALID_TRANSITION" }));
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.publish]);
    const { result } = renderHook(() => useFormAnnouncementPublish(usePublishSlot(), ID, 1), { wrapper });
    await act(async () => {
      await expect(result.current.submit({})).rejects.toBeInstanceOf(ApiClientError);
    });
    expect(result.current.status).toBe("failure");
  });

  it("a 409 IDEMPOTENCY_CONFLICT releases the key so a new attempt gets a new key", async () => {
    vi.mocked(announcementService.publish)
      .mockRejectedValueOnce(new ApiClientError(409, "Konflik", { code: "IDEMPOTENCY_CONFLICT" }))
      .mockResolvedValueOnce({ number: 1 } as never);
    const { wrapper } = makeWrapper([PERMISSIONS.announcement.publish]);
    const { result } = renderHook(() => useFormAnnouncementPublish(usePublishSlot(), ID, 1), { wrapper });
    await act(async () => {
      await result.current.submit({}).catch(() => undefined);
    });
    await act(async () => {
      result.current.settle();
    });
    await act(async () => {
      await result.current.submit({});
    });
    const calls = vi.mocked(announcementService.publish).mock.calls;
    expect(calls[1]?.[2].idempotency_key).not.toBe(calls[0]?.[2].idempotency_key);
  });
});
