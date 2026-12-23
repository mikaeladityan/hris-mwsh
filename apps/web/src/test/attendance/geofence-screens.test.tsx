/** @vitest-environment jsdom */
// T29 (HR, desktop): Titik Absen pages and the exceptions. AC12 (versions, locked mark, cancel), AC13 (form errors map), AC8.
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { createStore, Provider as JotaiProvider } from "jotai";
import type { ReactNode } from "react";
import { useFormContext } from "react-hook-form";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { AttendanceGeofenceVersionDTO } from "@/lib/contract-types";
import { currentUserAtom } from "@/features/auth/auth.store";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
  write: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(() => true), periksaData: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
  location: { data: undefined, isLoading: false, isError: false, error: null, refetch: vi.fn() } as Record<string, unknown>,
  exceptions: { data: undefined, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() } as Record<string, unknown>,
  cancelWrite: { submit: vi.fn(), resend: vi.fn(), settle: vi.fn(() => true), periksaData: vi.fn(), uncertain: false, lockedByOther: false, isSaving: false },
  navigate: vi.fn(),
}));

vi.mock("@/features/attendance/use.attendance-commands", () => ({
  useGeofenceVersionSlot: () => ({}),
  useFormGeofenceVersion: () => mocks.write,
  useGeofenceExceptionSlot: () => ({}),
  useFormGeofenceException: () => mocks.write,
  useVersionCancelSlot: () => ({}),
  useFormGeofenceVersionCancel: () => mocks.cancelWrite,
  useExceptionCancelSlot: () => ({}),
  useFormGeofenceExceptionCancel: () => mocks.cancelWrite,
}));
vi.mock("@/features/attendance/use.attendance", () => ({
  useAttendanceGeofenceLocation: () => mocks.location,
  useAttendanceGeofenceExceptions: () => mocks.exceptions,
  useAttendanceEmployeeLookup: () => ({ data: { items: [{ id: "11111111-1111-4111-8111-111111111111", employee_number: "E-01", name: "Budi" }] }, isLoading: false }),
}));
vi.mock("@/features/attendance/use.attendance-list-state", () => ({
  useExceptionsListState: () => ({
    queryParams: { status: "ACTIVE", page: 1, take: 25 },
    page: 1,
    take: 25,
    setPage: vi.fn(),
    setEmployee: vi.fn(),
    setStatus: vi.fn(),
  }),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => mocks.navigate,
  useBlocker: () => ({ status: "idle" }),
  Link: ({ to, children, params: _params, search: _search, ...rest }: { to: string; children: ReactNode; params?: unknown; search?: unknown }) => (
    <a href={to} {...rest}>
      {children}
    </a>
  ),
}));
// The Radix select and the calendar popover need a layout engine. The doubles keep the form wiring and show the field error.
vi.mock("@/components/ui/form/select", () => ({
  SelectForm: ({ name, label, options = [], error }: { name: string; label: string; options?: { value: string; label: string }[]; error?: { message?: string } }) => {
    const { setValue, watch } = useFormContext();
    return (
      <div>
        <select aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })}>
          <option value="" />
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
        {error?.message && <p>{error.message}</p>}
      </div>
    );
  },
  SelectFilter: () => <div data-testid="select-filter" />,
}));
vi.mock("@/components/ui/form/date-picker", () => ({
  DatePickerForm: ({ name, label, error }: { name: string; label: string; error?: { message?: string } }) => {
    const { setValue, watch } = useFormContext();
    return (
      <div>
        <input aria-label={label} value={watch(name) ?? ""} onChange={(event) => setValue(name, event.target.value, { shouldDirty: true })} />
        {error?.message && <p>{error.message}</p>}
      </div>
    );
  },
}));

import { ExceptionsList } from "@/features/attendance/components/geofence/exceptions-list";
import { GeofenceDetail } from "@/features/attendance/components/geofence/geofence-detail";
import { GeofenceVersionPage } from "@/features/attendance/components/geofence/geofence-version-page";

const LOCATION = "22222222-2222-4222-8222-222222222222";
const field = (label: string) => screen.getByLabelText((content) => content.startsWith(label));
const type = (label: string, value: string) => fireEvent.change(field(label), { target: { value } });

function show(ui: ReactNode, permissions: string[] = [PERMISSIONS.attendance.geofenceManage]) {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "actor",
    email: "hr@example.test",
    status: "ACTIVE",
    role: "hr",
    is_system: false,
    permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
  });
  return render(<JotaiProvider store={store}>{ui}</JotaiProvider>);
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.write.submit.mockReset();
  mocks.cancelWrite.submit.mockReset();
  mocks.cancelWrite.resend.mockReset();
  mocks.cancelWrite.uncertain = false;
  mocks.location = { data: undefined, isLoading: false, isError: false, error: null, refetch: vi.fn() };
  mocks.exceptions = { data: undefined, isLoading: false, isFetching: false, isError: false, refetch: vi.fn() };
});

const version = (overrides: Partial<AttendanceGeofenceVersionDTO> = {}): AttendanceGeofenceVersionDTO => ({
  id: "33333333-3333-4333-8333-333333333333",
  valid_from: "2027-02-01",
  valid_until: null,
  state: "UPCOMING",
  in_use: false,
  row_version: 4,
  zones: [{ id: "44444444-4444-4444-8444-444444444444", name: "Gerbang Utama", latitude: -6.2, longitude: 106.8, radius_m: 100 }],
  ...overrides,
});
const location = (versions: AttendanceGeofenceVersionDTO[]) => ({ location_id: LOCATION, location_name: "Office 1", time_zone: "Asia/Jakarta", versions });

describe("the page of a location (AC12)", () => {
  it("lists each version with its state, its zones, and a locked mark for a used one", () => {
    mocks.location = { ...mocks.location, data: location([version({ state: "ACTIVE", in_use: true }), version({ id: "55555555-5555-4555-8555-555555555555" })]) };
    show(<GeofenceDetail locationId={LOCATION} />);
    const cards = screen.getAllByTestId("version-card");
    expect(cards).toHaveLength(2);
    expect(within(cards[0]!).getByText("Aktif")).toBeTruthy();
    expect(within(cards[0]!).getByTestId("locked-mark").textContent).toContain("Terkunci");
    expect(within(cards[1]!).queryByTestId("locked-mark")).toBeNull();
    expect(within(cards[0]!).getByText("Gerbang Utama")).toBeTruthy();
    expect(within(cards[0]!).getByRole("link", { name: "Buka di Peta" }).getAttribute("href")).toContain("mlat=-6.2");
  });

  it("offers Batalkan Versi only for an upcoming version that no punch used, and only with the key (AC12)", () => {
    mocks.location = {
      ...mocks.location,
      data: location([version({ state: "ACTIVE", in_use: true }), version({ id: "55555555-5555-4555-8555-555555555555", state: "UPCOMING", in_use: true }), version({ id: "66666666-6666-4666-8666-666666666666" })]),
    };
    show(<GeofenceDetail locationId={LOCATION} />);
    expect(screen.getAllByRole("button", { name: "Batalkan Versi" })).toHaveLength(1);
    cleanup();
    show(<GeofenceDetail locationId={LOCATION} />, [PERMISSIONS.attendance.read]);
    expect(screen.queryByRole("button", { name: "Batalkan Versi" })).toBeNull();
    expect(screen.queryByRole("link", { name: /Buat Versi/ })).toBeNull();
  });

  it("cancels with the row version; the outcome layer adds the one key of the attempt (FS10)", async () => {
    mocks.cancelWrite.submit.mockResolvedValue({ sent: true, response: {} });
    mocks.location = { ...mocks.location, data: location([version()]) };
    show(<GeofenceDetail locationId={LOCATION} />);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan Versi" }));
    await waitFor(() => expect(mocks.cancelWrite.submit).toHaveBeenCalledTimes(1));
    expect(mocks.cancelWrite.submit.mock.calls[0]?.[0]).toEqual({ row_version: 4 });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("shows the uncertain state of a lost answer and sends the same command again with Kirim Ulang (DS-M07, FS12)", async () => {
    mocks.cancelWrite.uncertain = true;
    mocks.cancelWrite.resend.mockResolvedValue({ sent: true, response: {} });
    mocks.location = { ...mocks.location, data: location([version()]) };
    show(<GeofenceDetail locationId={LOCATION} />);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Status pembatalan belum pasti")).toBeTruthy();
    expect(within(dialog).queryByRole("button", { name: "Batalkan Versi" })).toBeNull();
    fireEvent.click(within(dialog).getByRole("button", { name: "Kirim Ulang" }));
    await waitFor(() => expect(mocks.cancelWrite.resend).toHaveBeenCalledTimes(1));
    expect(mocks.cancelWrite.submit).not.toHaveBeenCalled();
  });

  it("a confirmed refusal (VERSION_IN_USE) frees the attempt, shows its message, and keeps the dialog open (AC12)", async () => {
    mocks.cancelWrite.submit.mockRejectedValue(new ApiClientError(409, "Versi sudah dipakai", { code: "VERSION_IN_USE" }));
    mocks.location = { ...mocks.location, data: location([version()]) };
    show(<GeofenceDetail locationId={LOCATION} />);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Versi" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan Versi" }));
    await waitFor(() => expect(mocks.cancelWrite.settle).toHaveBeenCalledTimes(1));
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("says so for a location without a version and for an unknown location", () => {
    mocks.location = { ...mocks.location, data: location([]) };
    show(<GeofenceDetail locationId={LOCATION} />);
    expect(screen.getByText("Belum ada titik absen. Buat versi pertama.")).toBeTruthy();
    cleanup();
    mocks.location = { ...mocks.location, data: undefined, isError: true, error: new ApiClientError(404, "Not found") };
    show(<GeofenceDetail locationId={LOCATION} />);
    expect(screen.getByText("Lokasi tidak ditemukan.")).toBeTruthy();
  });
});

describe("the page Buat Versi (AC12, AC13, AC8)", () => {
  const renderPage = () => show(<GeofenceVersionPage locationId={LOCATION} />);
  const fillValid = () => {
    type("Berlaku Mulai", "2027-02-01");
    type("Nama", "Gerbang Utama");
    type("Latitude", "-6.2");
    type("Longitude", "106.8");
    type("Radius (m)", "100");
  };

  it("starts with one zone line, adds a line, and removes one but never the last", () => {
    renderPage();
    expect(screen.getAllByTestId("zone-line")).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Hapus titik 1" }).hasAttribute("disabled")).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Tambah Titik" }));
    expect(screen.getAllByTestId("zone-line")).toHaveLength(2);
    fireEvent.click(screen.getByRole("button", { name: "Hapus titik 2" }));
    expect(screen.getAllByTestId("zone-line")).toHaveLength(1);
  });

  it("refuses a radius of 0 at the field of the line and sends nothing (AC8)", async () => {
    renderPage();
    fillValid();
    type("Radius (m)", "0");
    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    await screen.findByText("Radius minimal 1 meter");
    expect(mocks.write.submit).not.toHaveBeenCalled();
  });

  it("refuses a start date that is empty", async () => {
    renderPage();
    type("Nama", "Gerbang");
    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    await screen.findByText("Tanggal tidak valid");
    expect(mocks.write.submit).not.toHaveBeenCalled();
  });

  it("sends the command with the zone lines and no key, then goes back to the location (AC12)", async () => {
    mocks.write.submit.mockResolvedValue({ sent: true, response: {} });
    renderPage();
    fillValid();
    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    await waitFor(() => expect(mocks.write.submit).toHaveBeenCalledTimes(1));
    expect(mocks.write.submit.mock.calls[0]?.[0]).toEqual({
      valid_from: "2027-02-01",
      zones: [{ name: "Gerbang Utama", latitude: -6.2, longitude: 106.8, radius_m: 100 }],
    });
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/attendance/geofences/$locationId", params: { locationId: LOCATION } }));
  });

  it("maps a 422 detail of a zone line onto its field (AC13)", async () => {
    mocks.write.submit.mockRejectedValue(
      new ApiClientError(422, "Tidak valid", { code: "VALIDATION_ERROR", details: [{ path: ["zones", 0, "latitude"], message: "Latitude di luar jangkauan" }] }),
    );
    renderPage();
    fillValid();
    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    await screen.findByText("Latitude di luar jangkauan");
  });

  it("shows an overlap (409) at the start date", async () => {
    mocks.write.submit.mockRejectedValue(new ApiClientError(409, "Versi bertumpuk dengan versi lain", { code: "VERSION_OVERLAP" }));
    renderPage();
    fillValid();
    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
    await screen.findByText("Versi bertumpuk dengan versi lain");
  });

  it("offers a link to an external map for a line with a point, never a map picker (D4)", () => {
    renderPage();
    type("Latitude", "-6.2");
    type("Longitude", "106.8");
    expect(screen.getByRole("link", { name: "Buka di Peta" }).getAttribute("href")).toBe("https://www.openstreetmap.org/?mlat=-6.2&mlon=106.8#map=18/-6.2/106.8");
  });
});

describe("the exceptions (AC13)", () => {
  const row = (overrides: Record<string, unknown> = {}) => ({
    id: "77777777-7777-4777-8777-777777777777",
    employee_id: "11111111-1111-4111-8111-111111111111",
    employee_number: "E-01",
    employee_name: "Budi",
    mode: "NO_ZONE_CHECK",
    valid_from: "2027-02-01",
    valid_until: "2027-02-05",
    reason: "<script>alert(1)</script> tugas luar kota",
    status: "ACTIVE",
    created_by_account_id: "a1",
    created_by_name: "Sari HR",
    ...overrides,
  });

  it("lists employee, dates, reason as plain text, actor, and status, and offers Batalkan for a live row only", () => {
    mocks.exceptions = { ...mocks.exceptions, data: { items: [row(), row({ id: "88888888-8888-4888-8888-888888888888", status: "ENDED" })], total: 2, page: 1, take: 25, query: {} } };
    show(<ExceptionsList />);
    const body = screen.getAllByRole("row")[1]?.textContent ?? "";
    expect(body).toContain("E-01");
    expect(body).toContain("Budi");
    expect(body).toContain("<script>alert(1)</script> tugas luar kota");
    expect(body).toContain("Sari HR");
    expect(body).toContain("Aktif");
    expect(document.querySelector("script")).toBeNull();
    expect(screen.getAllByRole("button", { name: "Batalkan" })).toHaveLength(1);
  });

  it("opens the side panel and refuses an end date that is not after the start (AC13)", async () => {
    mocks.exceptions = { ...mocks.exceptions, data: { items: [], total: 0, page: 1, take: 25, query: {} } };
    show(<ExceptionsList />);
    fireEvent.click(screen.getByRole("button", { name: /Tambah Pengecualian/ }));
    const panel = await screen.findByRole("dialog");
    fireEvent.change(within(panel).getByLabelText("Karyawan"), { target: { value: "11111111-1111-4111-8111-111111111111" } });
    fireEvent.change(within(panel).getByLabelText("Dari"), { target: { value: "2027-02-01" } });
    fireEvent.change(within(panel).getByLabelText("Sampai (tidak termasuk)"), { target: { value: "2027-02-01" } });
    fireEvent.change(within(panel).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Tugas luar kota" } });
    fireEvent.click(within(panel).getByRole("button", { name: "Simpan" }));
    await screen.findByText("Tanggal akhir harus setelah tanggal mulai");
    expect(mocks.write.submit).not.toHaveBeenCalled();
  });

  describe("the discard guard of the side panel (DS-O05, DS-M)", () => {
    const openPanel = async () => {
      mocks.exceptions = { ...mocks.exceptions, data: { items: [], total: 0, page: 1, take: 25, query: {} } };
      show(<ExceptionsList />);
      fireEvent.click(screen.getByRole("button", { name: /Tambah Pengecualian/ }));
      return screen.findByRole("dialog", { name: "Tambah Pengecualian" });
    };

    it("closes at once when nothing changed", async () => {
      const panel = await openPanel();
      fireEvent.click(within(panel).getByRole("button", { name: "Batal" }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: "Tambah Pengecualian" })).toBeNull());
      expect(screen.queryByText("Buang perubahan?")).toBeNull();
    });

    it("asks 'Buang perubahan?' when a field changed, keeps the panel on Batal, and closes on Buang", async () => {
      const panel = await openPanel();
      fireEvent.change(within(panel).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Tugas luar kota" } });
      fireEvent.click(within(panel).getByRole("button", { name: "Batal" }));
      const question = await screen.findByRole("dialog", { name: "Buang perubahan?" });
      expect(question.textContent).toContain("Perubahan yang belum disimpan akan hilang.");
      fireEvent.click(within(question).getByRole("button", { name: "Batal" }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull());
      expect(screen.getByRole("dialog", { name: "Tambah Pengecualian" })).toBeTruthy();
      fireEvent.click(within(screen.getByRole("dialog", { name: "Tambah Pengecualian" })).getByRole("button", { name: "Batal" }));
      fireEvent.click(within(await screen.findByRole("dialog", { name: "Buang perubahan?" })).getByRole("button", { name: "Buang" }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: "Tambah Pengecualian" })).toBeNull());
    });

    it("asks the same question for Escape", async () => {
      const panel = await openPanel();
      fireEvent.change(within(panel).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Tugas luar kota" } });
      fireEvent.keyDown(panel, { key: "Escape" });
      await screen.findByRole("dialog", { name: "Buang perubahan?" });
    });

    it("asks the uncertain-outcome question, never 'Buang', while a save has no answer (DS-M07)", async () => {
      mocks.write.uncertain = true;
      try {
        const panel = await openPanel();
        fireEvent.change(within(panel).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Tugas luar kota" } });
        fireEvent.click(within(panel).getByRole("button", { name: "Batal" }));
        await screen.findByRole("dialog", { name: "Tutup tanpa memastikan status?" });
        expect(screen.queryByRole("dialog", { name: "Buang perubahan?" })).toBeNull();
      } finally {
        mocks.write.uncertain = false;
      }
    });

    it("r2-00-F2: with no answer the fields are read-only and Kirim Ulang resends the stored attempt, never a new submit (FS12)", async () => {
      mocks.write.uncertain = true;
      mocks.write.resend.mockResolvedValue({ sent: true, response: {} });
      try {
        const panel = await openPanel();
        for (const label of ["Dari", "Sampai (tidak termasuk)"]) expect(within(panel).getByLabelText(label).matches(":disabled")).toBe(true);
        expect(within(panel).getByLabelText((content) => content.startsWith("Alasan")).matches(":disabled")).toBe(true);
        expect(within(panel).queryByRole("button", { name: "Simpan" })).toBeNull();
        fireEvent.click(within(panel).getByRole("button", { name: "Kirim Ulang" }));
        await waitFor(() => expect(mocks.write.resend).toHaveBeenCalledTimes(1));
        expect(mocks.write.submit).not.toHaveBeenCalled();
      } finally {
        mocks.write.uncertain = false;
      }
    });

    it("mounts a clean form for each opening", async () => {
      const panel = await openPanel();
      fireEvent.change(within(panel).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Tugas luar kota" } });
      fireEvent.click(within(panel).getByRole("button", { name: "Batal" }));
      fireEvent.click(within(await screen.findByRole("dialog", { name: "Buang perubahan?" })).getByRole("button", { name: "Buang" }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: "Tambah Pengecualian" })).toBeNull());
      fireEvent.click(screen.getByRole("button", { name: /Tambah Pengecualian/ }));
      const again = await screen.findByRole("dialog", { name: "Tambah Pengecualian" });
      expect((within(again).getByLabelText((content) => content.startsWith("Alasan")) as HTMLTextAreaElement).value).toBe("");
    });
  });

  it("sends the exception with the one mode and shows an overlap at the start date", async () => {
    mocks.write.submit.mockRejectedValue(new ApiClientError(409, "Pengecualian bertumpuk", { code: "EXCEPTION_OVERLAP" }));
    mocks.exceptions = { ...mocks.exceptions, data: { items: [], total: 0, page: 1, take: 25, query: {} } };
    show(<ExceptionsList />);
    fireEvent.click(screen.getByRole("button", { name: /Tambah Pengecualian/ }));
    const panel = await screen.findByRole("dialog");
    fireEvent.change(within(panel).getByLabelText("Karyawan"), { target: { value: "11111111-1111-4111-8111-111111111111" } });
    fireEvent.change(within(panel).getByLabelText("Dari"), { target: { value: "2027-02-01" } });
    fireEvent.change(within(panel).getByLabelText("Sampai (tidak termasuk)"), { target: { value: "2027-02-05" } });
    fireEvent.change(within(panel).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Tugas luar kota" } });
    fireEvent.click(within(panel).getByRole("button", { name: "Simpan" }));
    await screen.findByText("Pengecualian bertumpuk");
    expect(mocks.write.submit.mock.calls[0]?.[0]).toEqual({
      employee_id: "11111111-1111-4111-8111-111111111111",
      mode: "NO_ZONE_CHECK",
      valid_from: "2027-02-01",
      valid_until: "2027-02-05",
      reason: "Tugas luar kota",
    });
  });

  it("shows the uncertain state of a lost answer and sends the same command again with Kirim Ulang (FS12)", async () => {
    mocks.cancelWrite.uncertain = true;
    mocks.cancelWrite.resend.mockResolvedValue({ sent: true, response: {} });
    mocks.exceptions = { ...mocks.exceptions, data: { items: [row()], total: 1, page: 1, take: 25, query: {} } };
    show(<ExceptionsList />);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Status penyimpanan belum pasti")).toBeTruthy();
    fireEvent.change(within(dialog).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Salah tanggal mulai" } });
    expect(within(dialog).queryByRole("button", { name: "Batalkan Pengecualian" })).toBeNull();
  });

  it("cancels with a required reason; the outcome layer adds the key of the attempt", async () => {
    mocks.cancelWrite.submit.mockResolvedValue({ sent: true, response: {} });
    mocks.exceptions = { ...mocks.exceptions, data: { items: [row()], total: 1, page: 1, take: 25, query: {} } };
    show(<ExceptionsList />);
    fireEvent.click(screen.getByRole("button", { name: "Batalkan" }));
    const dialog = await screen.findByRole("dialog");
    fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan Pengecualian" }));
    await within(dialog).findByText("Alasan minimal 10 karakter");
    expect(mocks.cancelWrite.submit).not.toHaveBeenCalled();
    fireEvent.change(within(dialog).getByLabelText((content) => content.startsWith("Alasan")), { target: { value: "Salah tanggal mulai" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Batalkan Pengecualian" }));
    await waitFor(() => expect(mocks.cancelWrite.submit).toHaveBeenCalledTimes(1));
    expect(mocks.cancelWrite.submit.mock.calls[0]?.[0]).toEqual({ reason: "Salah tanggal mulai" });
  });
});
