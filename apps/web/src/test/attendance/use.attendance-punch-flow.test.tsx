/** @vitest-environment jsdom */
// The punch flow on the shared outcome layer (FS10, FS12): one key for each attempt, a lost answer keeps the key and the
// payload, only a proven refusal releases the attempt, and the codes after the replay check come from api.md.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

vi.mock("@/features/attendance/attendance.service", () => ({
  createChallenge: vi.fn(),
  clockIn: vi.fn(),
  clockOut: vi.fn(),
}));
vi.mock("@/features/attendance/geolocation", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/features/attendance/geolocation")>()),
  readPosition: vi.fn(),
}));
vi.mock("@/features/attendance/device-id", () => ({ getDeviceId: () => "d".repeat(32) }));

import * as attendanceService from "@/features/attendance/attendance.service";
import { PositionError, readPosition } from "@/features/attendance/geolocation";
import { PUNCH_POST_REPLAY_CODES, usePunchSlot } from "@/features/attendance/use.attendance-commands";
import { usePunchFlow } from "@/features/attendance/use.attendance-punch-flow";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const reading = { latitude: -6.2, longitude: 106.8, accuracy_m: 12, position_at: "2027-01-05T02:00:00.000Z" };
const photo = new File([new Uint8Array(10)], "selfie.jpg", { type: "image/jpeg" });
const stored = { punch_id: "p1", zone_result: "IN_ZONE" } as never;

function wrapper({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return (
    <Provider store={createStore()}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </Provider>
  );
}

let challengeCount = 0;
beforeEach(() => {
  challengeCount = 0;
  vi.mocked(attendanceService.createChallenge).mockImplementation(async () => ({ challenge: `challenge-${++challengeCount}-`.padEnd(20, "x"), expires_at: "2027-01-05T02:02:00Z" }));
  vi.mocked(readPosition).mockResolvedValue(reading);
  Object.defineProperty(window.navigator, "onLine", { configurable: true, value: true });
});
afterEach(() => vi.resetAllMocks());

const useFlow = (onDone: () => void, kind: "clock-in" | "clock-out" = "clock-in") => usePunchFlow({ kind, slot: usePunchSlot(), onDone });

async function reachConfirm(onDone = vi.fn(), kind: "clock-in" | "clock-out" = "clock-in") {
  const hook = renderHook(() => useFlow(onDone, kind), { wrapper });
  await act(async () => {
    await hook.result.current.begin();
  });
  act(() => hook.result.current.goToPhoto());
  act(() => hook.result.current.setPhoto(photo));
  act(() => hook.result.current.goToConfirm());
  return { ...hook, onDone };
}
const sendOnce = async (result: { current: ReturnType<typeof useFlow> }, note?: string) => {
  await act(async () => {
    await result.current.send(note);
  });
};

describe("begin: the challenge first, then the position (api.md → The challenge flow)", () => {
  it("asks the challenge and then reads the position, and stays on the step Lokasi", async () => {
    const order: string[] = [];
    vi.mocked(attendanceService.createChallenge).mockImplementation(async () => {
      order.push("challenge");
      return { challenge: "c".repeat(20), expires_at: "x" };
    });
    vi.mocked(readPosition).mockImplementation(async () => {
      order.push("position");
      return reading;
    });
    const { result } = renderHook(() => useFlow(vi.fn()), { wrapper });
    await act(async () => {
      await result.current.begin();
    });
    expect(order).toEqual(["challenge", "position"]);
    expect(result.current.step).toBe("location");
    expect(result.current.position).toEqual(reading);
  });

  it("shows the browser text when the position is denied and sends nothing", async () => {
    vi.mocked(readPosition).mockRejectedValue(new PositionError("DENIED"));
    const { result } = renderHook(() => useFlow(vi.fn()), { wrapper });
    await act(async () => {
      await result.current.begin();
    });
    expect(result.current.notice).toMatchObject({ tone: "error", text: "Izinkan akses lokasi di pengaturan browser." });
    expect(result.current.position).toBeNull();
    expect(attendanceService.clockIn).not.toHaveBeenCalled();
  });

  it("shows a retry text when the challenge cannot be had", async () => {
    vi.mocked(attendanceService.createChallenge).mockRejectedValue(new ApiClientError(429, "Terlalu banyak", { code: "RATE_LIMITED" }));
    const { result } = renderHook(() => useFlow(vi.fn()), { wrapper });
    await act(async () => {
      await result.current.begin();
    });
    expect(result.current.notice?.text).toBe("Absen belum bisa dimulai. Coba lagi sebentar lagi.");
    expect(readPosition).not.toHaveBeenCalled();
  });
});

describe("send: only the fields of the contract (BR2, BR5, BR35, AC3)", () => {
  it("sends the challenge, the position, the device id, one UUID key, and the photo to clockIn", async () => {
    vi.mocked(attendanceService.clockIn).mockResolvedValue(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    expect(attendanceService.clockOut).not.toHaveBeenCalled();
    const input = vi.mocked(attendanceService.clockIn).mock.calls[0]?.[0];
    expect(input).toMatchObject({ ...reading, device_id: "d".repeat(32), photo });
    expect(input?.challenge).toMatch(/^challenge-1-/);
    expect(input?.idempotency_key).toMatch(UUID);
    expect(Object.keys(input ?? {}).sort()).toEqual(
      ["accuracy_m", "challenge", "device_id", "idempotency_key", "latitude", "longitude", "photo", "position_at"].sort(),
    );
    expect(onDone).toHaveBeenCalledWith(stored);
  });

  it("sends a Clock Out to clockOut", async () => {
    vi.mocked(attendanceService.clockOut).mockResolvedValue(stored);
    const { result } = await reachConfirm(vi.fn(), "clock-out");
    await sendOnce(result);
    expect(attendanceService.clockOut).toHaveBeenCalledTimes(1);
    expect(attendanceService.clockIn).not.toHaveBeenCalled();
  });

  it("a new punch after a success takes a new key", async () => {
    vi.mocked(attendanceService.clockIn).mockResolvedValue(stored);
    const first = await reachConfirm();
    await sendOnce(first.result);
    first.unmount();
    const second = await reachConfirm();
    await sendOnce(second.result);
    const keys = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input.idempotency_key);
    expect(new Set(keys).size).toBe(2);
  });
});

describe("NOTE_REQUIRED opens the step Catatan (BR48, AC11, AC68)", () => {
  it("AC68: Given WFO and a point outside the zone, when the punch has no note, then NOTE_REQUIRED and the challenge stays unused; when the person sends again with a note of 10 characters, then the same key and the same challenge go, and the punch is stored with the note", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED", details: { zone_result: "OUT_OF_ZONE" } }))
      .mockResolvedValueOnce(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.step).toBe("note"));
    expect(result.current.noteZone).toBe("OUT_OF_ZONE");
    // Nothing was stored, and the screen asked no new challenge: it is still the one of the first send.
    expect(attendanceService.createChallenge).toHaveBeenCalledTimes(1);
    expect(onDone).not.toHaveBeenCalled();
    await sendOnce(result, "Macet total");
    const [first, second] = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(second?.idempotency_key).toBe(first?.idempotency_key);
    expect(second?.challenge).toBe(first?.challenge);
    expect(second?.note).toBe("Macet total");
    expect(first?.note).toBeUndefined();
    expect(attendanceService.createChallenge).toHaveBeenCalledTimes(1);
    expect(onDone).toHaveBeenCalledWith(stored);
  });

  it("a note after NOTE_REQUIRED and then a lost answer resends the same key with the note", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED" }))
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockResolvedValueOnce(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.step).toBe("note"));
    await sendOnce(result, "Macet total");
    await waitFor(() => expect(result.current.notice?.canResend).toBe(true));
    await act(async () => {
      await result.current.resend();
    });
    const inputs = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(new Set(inputs.map((input) => input.idempotency_key)).size).toBe(1);
    expect(inputs[2]?.note).toBe("Macet total");
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("is a proven refusal that stored nothing: the attempt is released, the step Catatan opens, and the send with the note keeps the challenge", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED" }))
      .mockResolvedValueOnce(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.step).toBe("note"));
    expect(result.current.notice).toBeNull();
    await sendOnce(result, "Macet di jalan tol");
    const [first, second] = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(first?.note).toBeUndefined();
    expect(second).toMatchObject({ note: "Macet di jalan tol", challenge: first?.challenge });
    // AC68: the first send stored nothing, so the send with the note keeps the key (the key identity leaves the note out).
    expect(second?.idempotency_key).toMatch(UUID);
    expect(second?.idempotency_key).toBe(first?.idempotency_key);
    expect(attendanceService.createChallenge).toHaveBeenCalledTimes(1);
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("a CHALLENGE_INVALID on the send with the note gets a new challenge and a new reading, keeps the note and the photo (api.md step 6)", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED" }))
      .mockRejectedValueOnce(new ApiClientError(422, "Sesi", { code: "CHALLENGE_INVALID" }))
      .mockResolvedValueOnce(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await sendOnce(result, "Macet di jalan tol");
    await waitFor(() => expect(attendanceService.createChallenge).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(result.current.step).toBe("note"));
    expect(result.current.photo).toBe(photo);
    await sendOnce(result, "Macet di jalan tol");
    const inputs = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(inputs[2]?.challenge).toMatch(/^challenge-2-/);
    expect(inputs[2]?.note).toBe("Macet di jalan tol");
    expect(onDone).toHaveBeenCalledTimes(1);
  });
});

describe("refusals show only the cause that the employee may know (AC7, AC70, AC71)", () => {
  it("LOW_ACCURACY goes back to the step Lokasi with its text", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new ApiClientError(422, "Akurasi", { code: "LOW_ACCURACY" }));
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.step).toBe("location"));
    expect(result.current.notice).toMatchObject({ tone: "error", text: "Akurasi lokasi kurang baik. Coba lagi di tempat terbuka." });
    expect(onDone).not.toHaveBeenCalled();
  });

  it("a 403 ACT_AS_BLOCKED shows the generic refusal and offers no Kirim Ulang (AB29, AC87)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new ApiClientError(403, "Aksi ini tidak tersedia saat act-as", { code: "ACT_AS_BLOCKED" }));
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice).toMatchObject({ tone: "error", text: "Absen ditolak. Hubungi HR.", canResend: false }));
    expect(attendanceService.clockIn).toHaveBeenCalledTimes(1);
  });

  it("SUSPICIOUS_PUNCH shows the generic text and names no flag", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValue(
      new ApiClientError(422, "Mencurigakan", { code: "SUSPICIOUS_PUNCH", flag: "IMPLAUSIBLE_TRAVEL" }),
    );
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice).toMatchObject({ tone: "error", text: "Absen ditolak. Hubungi HR." }));
    expect(JSON.stringify(result.current.notice)).not.toMatch(/IMPLAUSIBLE|TRAVEL|flag/i);
    expect(result.current.notice?.canResend).toBe(false);
  });

  it("a refusal frees the attempt: the next send is accepted; an unchanged retry keeps its key, a changed payload takes a new one (BR11, FS10)", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new ApiClientError(422, "Mencurigakan", { code: "SUSPICIOUS_PUNCH" }))
      .mockRejectedValueOnce(new ApiClientError(422, "Mencurigakan", { code: "SUSPICIOUS_PUNCH" }))
      .mockResolvedValueOnce(stored);
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice?.canResend).toBe(false));
    await sendOnce(result);
    await waitFor(() => expect(attendanceService.clockIn).toHaveBeenCalledTimes(2));
    // A new reading changes the payload.
    await act(async () => {
      await result.current.begin();
    });
    act(() => result.current.goToConfirm());
    await sendOnce(result);
    const keys = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input.idempotency_key);
    expect(keys[0]).toMatch(UUID);
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
  });

  it("a 409 IDEMPOTENCY_CONFLICT releases the key: the next send takes a new one", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new ApiClientError(409, "Kunci dipakai", { code: "IDEMPOTENCY_CONFLICT" }))
      .mockResolvedValueOnce(stored);
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(attendanceService.clockIn).toHaveBeenCalledTimes(1));
    await sendOnce(result);
    const keys = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input.idempotency_key);
    expect(keys[1]).not.toBe(keys[0]);
  });
});

describe("a lost answer is uncertain, never a failure (BR4, AC4, AC42, FS12)", () => {
  it("keeps the attempt: Kirim Ulang sends the same key, the same photo, and the same payload", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() =>
      expect(result.current.notice).toMatchObject({ tone: "warning", text: "Absen belum diketahui berhasil atau tidak.", canResend: true }),
    );
    expect(onDone).not.toHaveBeenCalled();
    await act(async () => {
      await result.current.resend();
    });
    const [first, second] = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input);
    expect(second?.idempotency_key).toBe(first?.idempotency_key);
    expect(second?.photo).toBe(first?.photo);
    expect(second).toEqual(first);
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("an offline phone shows 'belum terkirim' and also offers Kirim Ulang (AC42)", async () => {
    Object.defineProperty(window.navigator, "onLine", { configurable: true, value: false });
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new TypeError("Failed to fetch"));
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() =>
      expect(result.current.notice).toMatchObject({ text: "Absen belum terkirim. Periksa jaringan lalu coba lagi.", canResend: true }),
    );
  });

  it("a 5xx without a domain code is uncertain too", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new ApiClientError(502, "Bad gateway"));
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice).toMatchObject({ tone: "warning", canResend: true }));
  });

  it("a resend rejected with 429 stays uncertain with the same key (not a proven failure)", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockRejectedValueOnce(new ApiClientError(429, "Terlalu banyak", { code: "RATE_LIMITED" }))
      .mockResolvedValueOnce(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice?.canResend).toBe(true));
    await act(async () => {
      await result.current.resend();
    });
    expect(result.current.notice).toMatchObject({ tone: "warning", canResend: true });
    expect(onDone).not.toHaveBeenCalled();
    await act(async () => {
      await result.current.resend();
    });
    const keys = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input.idempotency_key);
    expect(new Set(keys).size).toBe(1);
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("a resend answered with a code of the checks after the replay check proves no punch was stored: the attempt is released (LOW_ACCURACY)", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockRejectedValueOnce(new ApiClientError(422, "Akurasi", { code: "LOW_ACCURACY" }))
      .mockResolvedValueOnce(stored);
    const { result, onDone } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice?.canResend).toBe(true));
    await act(async () => {
      await result.current.resend().catch(() => undefined);
    });
    await waitFor(() => expect(result.current.step).toBe("location"));
    expect(result.current.notice).toMatchObject({ tone: "error", text: "Akurasi lokasi kurang baik. Coba lagi di tempat terbuka.", canResend: false });
    // The next send is a new command.
    await act(async () => {
      await result.current.begin();
    });
    act(() => result.current.goToConfirm());
    await sendOnce(result);
    const keys = vi.mocked(attendanceService.clockIn).mock.calls.map(([input]) => input.idempotency_key);
    expect(keys[2]).not.toBe(keys[0]);
    expect(onDone).toHaveBeenCalledTimes(1);
  });

  it("a resend answered NOTE_REQUIRED opens the step Catatan (a listed code after the replay check)", async () => {
    vi.mocked(attendanceService.clockIn)
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockRejectedValueOnce(new ApiClientError(422, "Catatan wajib", { code: "NOTE_REQUIRED" }));
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice?.canResend).toBe(true));
    await act(async () => {
      await result.current.resend().catch(() => undefined);
    });
    await waitFor(() => expect(result.current.step).toBe("note"));
  });

  it("holds nothing in browser storage: the photo and the position stay in memory (BR49, AC73)", async () => {
    vi.mocked(attendanceService.clockIn).mockRejectedValue(new TypeError("Failed to fetch"));
    const { result } = await reachConfirm();
    await sendOnce(result);
    await waitFor(() => expect(result.current.notice?.canResend).toBe(true));
    expect(window.localStorage.length).toBe(0);
    expect(window.sessionStorage.length).toBe(0);
  });
});

describe("the codes after the replay check (api.md → The challenge flow, step 4)", () => {
  it("lists the checks that run after the key lookup, and none that runs before it", () => {
    expect([...PUNCH_POST_REPLAY_CODES].sort()).toEqual(
      [
        "ALREADY_CLOCKED_IN",
        "CHALLENGE_INVALID",
        "DAY_OFF",
        "LOW_ACCURACY",
        "NOTE_REQUIRED",
        "NOT_CLOCKED_IN",
        "NO_GEOFENCE",
        "NO_PLANNED_WORK",
        "OUTSIDE_EMPLOYMENT",
        "OUTSIDE_WINDOW",
        "PRIVACY_NOT_ACKNOWLEDGED",
        "RECORD_CLOSED",
        "SUSPICIOUS_PUNCH",
      ].sort(),
    );
    // The route validator, the rate limit, and the size check run before the key lookup: a resend cannot prove a failure with them.
    for (const code of ["VALIDATION_ERROR", "RATE_LIMITED", "PAYLOAD_TOO_LARGE", "IDEMPOTENCY_CONFLICT"]) {
      expect(PUNCH_POST_REPLAY_CODES).not.toContain(code);
    }
  });
});
