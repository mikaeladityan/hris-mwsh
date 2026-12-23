/** @vitest-environment jsdom */
// r2-00 (r3): the two HR side panels with the real command hooks. A lost answer locks the fields, and Kirim Ulang sends the
// same idempotency key and the same payload as the first send (FS10, FS12). Only the service (the BFF call) is a double.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import { useFormContext } from "react-hook-form";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ResponseAttendanceRecordDetailDTO } from "@/lib/contract-types";

vi.mock("@/features/attendance/attendance.service", () => ({
  correct: vi.fn(),
  createGeofenceException: vi.fn(),
}));
vi.mock("@/features/attendance/use.attendance", () => ({
  useAttendanceEmployeeLookup: () => ({ data: { items: [{ id: "11111111-1111-4111-8111-111111111111", employee_number: "E-01", name: "Budi" }] }, isLoading: false }),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useBlocker: () => ({ status: "idle" }),
}));
// The Radix select and the calendar popover need a layout engine. The doubles keep the form wiring.
vi.mock("@/components/ui/form/select", () => ({
  SelectForm: ({ name, label, options = [] }: { name: string; label: string; options?: { value: string; label: string }[] }) => {
    const { setValue, watch } = useFormContext();
    return (
      <select aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })}>
        <option value="" />
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    );
  },
}));
vi.mock("@/components/ui/form/date-picker", () => ({
  DatePickerForm: ({ name, label }: { name: string; label: string }) => {
    const { setValue, watch } = useFormContext();
    return <input aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })} />;
  },
}));

import * as attendanceService from "@/features/attendance/attendance.service";
import { CorrectionPanel } from "@/features/attendance/components/records/correction-panel";
import { ExceptionPanel } from "@/features/attendance/components/geofence/exception-panel";
import { useCorrectionSlot } from "@/features/attendance/use.attendance-commands";
import { currentUserAtom } from "@/features/auth/auth.store";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const detail = {
  id: "11111111-1111-4111-8111-111111111111",
  employee_id: "22222222-2222-4222-8222-222222222222",
  employee_number: "E-01",
  employee_name: "Budi",
  work_date: "2027-01-05",
  occurrence_no: 1,
  time_zone: "Asia/Jakarta",
  effective_in_at: "2027-01-05T02:40:00Z",
  row_version: 3,
  breaks: [],
} as unknown as ResponseAttendanceRecordDetailDTO;

function CorrectionHost({ onClose }: { onClose: () => void }) {
  const slot = useCorrectionSlot();
  return <CorrectionPanel detail={detail} slot={slot} open onClose={onClose} onReload={vi.fn()} />;
}

function show(ui: React.ReactNode) {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "actor",
    email: "hr@example.test",
    status: "ACTIVE",
    role: "hr",
    is_system: false,
    permissions: [],
    profile: { first_name: "Mika", last_name: null, photo: null },
  });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <JotaiProvider store={store}>
      <QueryClientProvider client={qc}>{ui}</QueryClientProvider>
    </JotaiProvider>,
  );
}

const field = (scope: HTMLElement, label: string) => within(scope).getByLabelText((content) => content.startsWith(label));

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

describe("a lost answer in a side panel (FS10, FS12)", () => {
  it("r2-00-F1: the correction panel locks the fields and Kirim Ulang sends the same key and payload", async () => {
    const onClose = vi.fn();
    vi.mocked(attendanceService.correct).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({} as never);
    show(<CorrectionHost onClose={onClose} />);
    const panel = screen.getByRole("dialog", { name: "Ubah Waktu" });
    fireEvent.change(field(panel, "Jam (JJ:MM)"), { target: { value: "09:00" } });
    fireEvent.change(field(panel, "Alasan"), { target: { value: "Lupa absen masuk" } });
    fireEvent.click(within(panel).getByRole("button", { name: "Simpan" }));
    const resend = await within(panel).findByRole("button", { name: "Kirim Ulang" });
    for (const label of ["Jenis", "Tanggal", "Jam (JJ:MM)", "Alasan"]) expect(field(panel, label).matches(":disabled")).toBe(true);
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(resend);
    await waitFor(() => expect(attendanceService.correct).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(attendanceService.correct).mock.calls;
    expect(second?.[0]).toBe(first?.[0]);
    expect(second?.[1].idempotency_key).toMatch(UUID);
    expect(second?.[1].idempotency_key).toBe(first?.[1].idempotency_key);
    expect(second?.[1]).toEqual(first?.[1]);
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });

  it("r2-00-F2: the exception panel locks the fields and Kirim Ulang sends the same key and payload", async () => {
    const onClose = vi.fn();
    vi.mocked(attendanceService.createGeofenceException).mockRejectedValueOnce(new TypeError("Failed to fetch")).mockResolvedValueOnce({} as never);
    show(<ExceptionPanel open onClose={onClose} />);
    const panel = await screen.findByRole("dialog", { name: "Tambah Pengecualian" });
    fireEvent.change(within(panel).getByLabelText("Karyawan"), { target: { value: "11111111-1111-4111-8111-111111111111" } });
    fireEvent.change(within(panel).getByLabelText("Dari"), { target: { value: "2027-02-01" } });
    fireEvent.change(within(panel).getByLabelText("Sampai (tidak termasuk)"), { target: { value: "2027-02-05" } });
    fireEvent.change(field(panel, "Alasan"), { target: { value: "Tugas luar kota" } });
    fireEvent.click(within(panel).getByRole("button", { name: "Simpan" }));
    const resend = await within(panel).findByRole("button", { name: "Kirim Ulang" });
    for (const label of ["Dari", "Sampai (tidak termasuk)", "Alasan"]) expect(field(panel, label).matches(":disabled")).toBe(true);
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(resend);
    await waitFor(() => expect(attendanceService.createGeofenceException).toHaveBeenCalledTimes(2));
    const [first, second] = vi.mocked(attendanceService.createGeofenceException).mock.calls.map(([body]) => body);
    expect(second?.idempotency_key).toMatch(UUID);
    expect(second?.idempotency_key).toBe(first?.idempotency_key);
    expect(second).toEqual(first);
    expect(second).toMatchObject({ employee_id: "11111111-1111-4111-8111-111111111111", valid_from: "2027-02-01", valid_until: "2027-02-05", reason: "Tugas luar kota" });
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
  });
});
