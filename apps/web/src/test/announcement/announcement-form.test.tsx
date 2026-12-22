/** @vitest-environment jsdom */
// T29: the HR create and edit form (announcement/ui.md; AC1, AC2, AC11 to AC16, AC21, AC35, AC52, AC53, BR10).
// The real form, fields, schema, and renderer; fakes only for the data hooks, the router, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseAnnouncementDTO, ResponseAnnouncementVersionDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  create: vi.fn(),
  update: vi.fn(),
  refetchDetail: vi.fn(),
  useAudienceCount: vi.fn(),
  config: { ack_required_default: false, default_display_days: 30 },
  detail: null as unknown,
  version: null as unknown,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => mocks.navigate,
  Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
    createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/announcement/use.announcement", () => ({
  useAnnouncementFormConfig: () => ({ data: mocks.config, isError: false, refetch: vi.fn() }),
  useAnnouncementDetail: () => ({ data: mocks.detail, isError: false, refetch: mocks.refetchDetail }),
  useAnnouncementVersion: () => ({ data: mocks.version, isError: false, refetch: vi.fn() }),
  useAudienceCount: (query: unknown) => {
    mocks.useAudienceCount(query);
    // An idle read (`null`) has no data, like the real hook with `skipToken`.
    return { data: query ? { matching_count: 340, fixed: false } : undefined };
  },
  useEmployeeLookup: () => ({ data: { items: [] }, isFetching: false }),
}));
vi.mock("@/features/announcement/use.announcement-form", () => ({
  useFormAnnouncementCreate: () => ({ mutateAsync: mocks.create, isPending: false }),
  useFormAnnouncementUpdate: () => ({ mutateAsync: mocks.update, isPending: false }),
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
  useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "co-1", name: "PT Maju" }] }] }, isLoading: false }),
  useLookupLocations: () => ({ data: { pages: [{ items: [] }] }, isLoading: false }),
  useLookupReferenceItems: () => ({ data: { pages: [{ items: [] }] }, isLoading: false }),
}));
vi.mock("@/features/organization/use.organization", () => ({
  useDivisionLookup: () => ({ data: { items: [] }, isLoading: false }),
  usePositionLookup: () => ({ data: { items: [] }, isLoading: false }),
}));

import { COUNT_EMPLOYEE_IDS_MAX, toCountQuery } from "@/features/announcement/components/audience-fields";
import { AnnouncementCreate } from "@/features/announcement/components/announcement-create";
import { AnnouncementEdit } from "@/features/announcement/components/announcement-edit";
import { AUDIENCE_OUT_OF_SCOPE_MESSAGE } from "@/features/announcement/announcement-form-errors";

const AUDIENCE: ResponseAnnouncementDTO["audience"] = {
  audience_mode: "filters",
  all_companies: false,
  companies: [{ id: "22222222-2222-4222-8222-222222222222", code: "MJ", name: "PT Maju" }],
  employee_types: [],
  divisions: [],
  positions: [],
  locations: [],
  employees: [],
};

const VERSION = {
  id: "ver-2",
  number: 2,
  status: "DRAFT",
  title: "Libur Akhir Tahun",
  body: "Kantor tutup.",
  ack_required: false,
  due_date: null,
  display_ends_at: "2027-01-10T16:59:59.000Z",
  publish_at: null,
  published_at: null,
} as ResponseAnnouncementVersionDTO; // reason: only the fields that the form reads

const detailOf = (overrides: Partial<ResponseAnnouncementDTO> = {}) =>
  ({
    id: "an-1",
    audience: AUDIENCE,
    recipients_fixed_at: null,
    updated_at: "2026-12-20T03:00:00.000Z",
    current_version: VERSION,
    open_version: VERSION,
    versions: [],
    ...overrides,
  }) as ResponseAnnouncementDTO; // reason: only the fields that the form reads

function renderWithUser(ui: ReactNode, permissions: string[] = [PERMISSIONS.announcement.manage]) {
  const store = createStore();
  store.set(currentUserAtom, {
    id: "me",
    email: "me@example.test",
    status: "ACTIVE",
    role: "hr",
    permissions,
    profile: { first_name: "Me", last_name: null, photo: null },
  });
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={queryClient}>
      <JotaiProvider store={store}>{ui}</JotaiProvider>
    </QueryClientProvider>,
  );
}

// The select popover (Radix, cmdk) needs these in jsdom.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
Element.prototype.scrollIntoView ??= () => undefined;

const ALL_COMPANIES = [PERMISSIONS.announcement.manage, PERMISSIONS.company.accessAll];

function fillValidCreate() {
  fireEvent.change(screen.getByLabelText("Judul"), { target: { value: "Libur Akhir Tahun" } });
  fireEvent.change(screen.getByLabelText(/Isi Pengumuman/), { target: { value: "Kantor tutup." } });
  fireEvent.click(screen.getByRole("checkbox", { name: /Semua Perusahaan/i }));
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-23T03:00:00.000Z"));
  mocks.config = { ack_required_default: false, default_display_days: 30 };
  mocks.detail = detailOf();
  mocks.version = VERSION;
  mocks.create.mockReset().mockResolvedValue({ id: "an-9" });
  mocks.update.mockReset().mockResolvedValue(VERSION);
  mocks.navigate.mockReset();
  mocks.refetchDetail.mockReset();
  mocks.useAudienceCount.mockReset();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("AnnouncementCreate", () => {
  it("sends every value explicitly with the Settings defaults and opens the detail (AC1, AC21, AC35)", async () => {
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    fillValidCreate();
    fireEvent.click(screen.getByRole("button", { name: "Buat Draf" }));

    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.create.mock.calls[0]?.[0]).toMatchObject({
      title: "Libur Akhir Tahun",
      body: "Kantor tutup.",
      ack_required: false,
      audience_mode: "filters",
      all_companies: true,
      display_ends_at: "2027-01-22T23:59:59+07:00",
    });
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/announcement/$id", params: { id: "an-9" } }));
  });

  it("shows the field and body messages of a 422 next to their fields (AC2, AC52)", async () => {
    mocks.create.mockRejectedValue(
      new ApiClientError(422, "Validasi gagal", {
        details: [
          { path: "title", message: "Judul sudah dipakai" },
          { path: "body", message: "Isi memakai format yang tidak didukung" },
        ],
      }),
    );
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    fillValidCreate();
    fireEvent.click(screen.getByRole("button", { name: "Buat Draf" }));

    expect(await screen.findByText("Judul sudah dipakai")).toBeTruthy();
    expect(await screen.findByText("Isi memakai format yang tidak didukung")).toBeTruthy();
    expect(mocks.navigate).not.toHaveBeenCalled();
  });

  it("ties the body error to the textarea through aria-describedby (q01-F1)", async () => {
    mocks.create.mockRejectedValue(
      new ApiClientError(422, "Validasi gagal", { details: [{ path: "body", message: "Isi memakai format yang tidak didukung" }] }),
    );
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    fillValidCreate();
    const textarea = screen.getByLabelText(/Isi Pengumuman/);
    expect(textarea.getAttribute("aria-describedby")).toBe("announcement-body-help");

    fireEvent.click(screen.getByRole("button", { name: "Buat Draf" }));

    const message = await screen.findByText("Isi memakai format yang tidak didukung");
    expect(message.id).not.toBe("");
    expect(textarea.getAttribute("aria-describedby")?.split(" ")).toContain(message.id);
  });

  it("shows a 404 as a note on the audience (AC12)", async () => {
    mocks.create.mockRejectedValue(new ApiClientError(404, "Not found", {}));
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    fillValidCreate();
    fireEvent.click(screen.getByRole("button", { name: "Buat Draf" }));

    expect(await screen.findByText(AUDIENCE_OUT_OF_SCOPE_MESSAGE)).toBeTruthy();
  });

  it("never shows the filter fields and the employee picker together (AC11)", () => {
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    expect(screen.getByText("Perusahaan")).toBeTruthy();
    expect(screen.queryByLabelText("Cari karyawan")).toBeNull();

    fireEvent.click(screen.getByRole("radio", { name: "Karyawan tertentu" }));

    expect(screen.getByLabelText("Cari karyawan")).toBeTruthy();
    expect(screen.queryByText("Perusahaan")).toBeNull();
    expect(screen.queryByRole("checkbox", { name: /Semua Perusahaan/i })).toBeNull();
  });

  it("offers Semua Perusahaan only with company:access:all (AC13)", () => {
    renderWithUser(<AnnouncementCreate />, [PERMISSIONS.announcement.manage]);
    expect(screen.queryByRole("checkbox", { name: /Semua Perusahaan/i })).toBeNull();
  });

  it("shows the recipient count helper once the audience is complete (AC15, AC16)", async () => {
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    expect(screen.queryByText(/Jumlah penerima hari ini/)).toBeNull();

    fireEvent.click(screen.getByRole("checkbox", { name: /Semua Perusahaan/i }));

    expect(await screen.findByText("340")).toBeTruthy();
    expect(screen.getByText(/Jumlah penerima hari ini/)).toBeTruthy();
  });

  it("shows Tenggat konfirmasi only when the flag is on", () => {
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    expect(screen.queryByText("Tenggat konfirmasi")).toBeNull();

    fireEvent.click(screen.getByRole("checkbox", { name: /Wajib konfirmasi baca/i }));

    expect(screen.getByText("Tenggat konfirmasi")).toBeTruthy();
  });

  it("starts with the flag of the Settings default (AC21)", () => {
    mocks.config = { ack_required_default: true, default_display_days: 14 };
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    expect(screen.getByText("Tenggat konfirmasi")).toBeTruthy();
    expect(screen.getByText(/14 hari/)).toBeTruthy();
  });

  it("previews the body through the renderer and the toolbar inserts Markdown (AC53)", () => {
    renderWithUser(<AnnouncementCreate />, ALL_COMPANIES);
    const body = screen.getByLabelText(/Isi Pengumuman/) as HTMLTextAreaElement;
    fireEvent.change(body, { target: { value: "Halo" } });
    body.setSelectionRange(0, 4);
    fireEvent.click(screen.getByRole("button", { name: /Tebal/ }));
    expect((screen.getByLabelText(/Isi Pengumuman/) as HTMLTextAreaElement).value).toBe("**Halo**");

    fireEvent.mouseDown(screen.getByRole("tab", { name: "Pratinjau" }));

    const bold = screen.getByText("Halo");
    expect(bold.tagName).toBe("STRONG");
    expect(screen.getByRole("button", { name: /Tebal/ }).hasAttribute("disabled")).toBe(true);
  });
});

describe("toCountQuery (the helper read of the audience)", () => {
  const ids = (n: number) => Array.from({ length: n }, (_, i) => `00000000-0000-4000-8000-${String(i).padStart(12, "0")}`);

  it("stays idle until the audience is complete", () => {
    expect(toCountQuery({ audience_mode: "filters", company_ids: [] })).toBeNull();
    expect(toCountQuery({ audience_mode: "employees", employee_ids: [] })).toBeNull();
  });

  it("sends the listed employees up to the URL budget of a GET server function, and skips a longer list", () => {
    expect(toCountQuery({ audience_mode: "employees", employee_ids: ids(COUNT_EMPLOYEE_IDS_MAX) })).not.toBeNull();
    expect(toCountQuery({ audience_mode: "employees", employee_ids: ids(COUNT_EMPLOYEE_IDS_MAX + 1) })).toBeNull();
  });
});

describe("AnnouncementEdit", () => {
  it("loads the stored values and sends the audience of an unlocked draft", async () => {
    renderWithUser(<AnnouncementEdit id="an-1" />);
    expect((screen.getByLabelText("Judul") as HTMLInputElement).value).toBe("Libur Akhir Tahun");

    fireEvent.change(screen.getByLabelText("Judul"), { target: { value: "Libur Baru" } });
    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() => expect(mocks.update).toHaveBeenCalledTimes(1));
    const call = mocks.update.mock.calls[0]?.[0] as { id: string; number: number; body: Record<string, unknown> };
    expect(call).toMatchObject({ id: "an-1", number: 2, body: { title: "Libur Baru", audience_mode: "filters" } });
    await waitFor(() => expect(mocks.navigate).toHaveBeenCalledWith({ to: "/announcement/$id", params: { id: "an-1" } }));
  });

  it("keeps the audience read-only and out of the body after the first publish (BR10)", async () => {
    mocks.detail = detailOf({ recipients_fixed_at: "2026-12-21T03:00:00.000Z" });
    renderWithUser(<AnnouncementEdit id="an-1" />);

    expect(screen.queryByRole("radio", { name: "Filter" })).toBeNull();
    expect(screen.getByText(/Audiens tidak dapat diubah/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() => expect(mocks.update).toHaveBeenCalledTimes(1));
    const call = mocks.update.mock.calls[0]?.[0] as { body: Record<string, unknown> };
    expect(call.body).toMatchObject({ title: "Libur Akhir Tahun" });
    expect(call.body).not.toHaveProperty("audience_mode");
    expect(call.body).not.toHaveProperty("company_ids");
  });

  it("reloads the detail on a 409 NOT_DRAFT", async () => {
    mocks.update.mockRejectedValue(new ApiClientError(409, "Versi bukan draf", { code: "NOT_DRAFT" }));
    renderWithUser(<AnnouncementEdit id="an-1" />);

    fireEvent.click(screen.getByRole("button", { name: "Simpan" }));

    await waitFor(() => expect(mocks.refetchDetail).toHaveBeenCalledTimes(1));
    expect(mocks.navigate).not.toHaveBeenCalled();
  });

  it("shows a notice and a link instead of the form for a version that is not a draft", () => {
    mocks.version = { ...VERSION, status: "PUBLISHED" };
    renderWithUser(<AnnouncementEdit id="an-1" version={2} />);

    expect(screen.getByText(/bukan draf/)).toBeTruthy();
    expect(screen.getByRole("link", { name: "Lihat Pengumuman" }).getAttribute("href")).toBe("/announcement/an-1");
    expect(screen.queryByLabelText("Judul")).toBeNull();
  });

  it("shows the stored employees as removable chips in the mode Karyawan tertentu", () => {
    mocks.detail = detailOf({
      audience: {
        ...AUDIENCE,
        audience_mode: "employees",
        companies: [],
        employees: [{ id: "11111111-1111-4111-8111-111111111111", employee_number: "E-001", full_name: "Budi" }],
      },
    });
    renderWithUser(<AnnouncementEdit id="an-1" />);

    expect(screen.getByText("Budi (E-001)")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Hapus Budi (E-001)" }));
    expect(screen.queryByText("Budi (E-001)")).toBeNull();
  });
});
