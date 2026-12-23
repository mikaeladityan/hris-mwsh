/** @vitest-environment jsdom */
// T30: the HR detail `/announcement/$id` (announcement/ui.md; AC1, AC5, AC9, AC19, AC36, AC45, AC53; FS03).
// The real page, actions, table, history, and renderer; fakes only for the data hooks, the router, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type {
  AnnouncementVersionStatus,
  ResponseAnnouncementDTO,
  ResponseAnnouncementRecipientDTO,
  ResponseAnnouncementVersionDTO,
} from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
  navigate: vi.fn(),
  deleteVersion: vi.fn(),
  createCorrection: vi.fn(),
  cancelSchedule: vi.fn(),
  setVersion: vi.fn(),
  setAckStatus: vi.fn(),
  setAckPage: vi.fn(),
  recipients: vi.fn(),
  detail: null as unknown,
  other: null as unknown,
  state: { version: undefined, ack_status: undefined, ack_page: 1, ack_take: 25 } as Record<string, unknown>,
  recipientData: { items: [], total: 0 } as unknown,
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useNavigate: () => mocks.navigate,
  Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
    createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/announcement/use.announcement", () => ({
  ANNOUNCEMENT_LIST_TAKE: 25,
  useAnnouncementDetail: () => ({ data: mocks.detail, isError: false, refetch: vi.fn() }),
  useAnnouncementVersion: () => ({ data: mocks.other, isError: false, refetch: vi.fn() }),
  useAnnouncementDetailState: () => ({
    state: mocks.state,
    setVersion: mocks.setVersion,
    setAckStatus: mocks.setAckStatus,
    setAckPage: mocks.setAckPage,
  }),
  useAnnouncementRecipients: (...args: unknown[]) => {
    mocks.recipients(...args);
    return { data: mocks.recipientData, isLoading: false, isError: false, refetch: vi.fn() };
  },
}));
// The dialogs have their own tests (T31); here the page only has to mount them.
vi.mock("@/features/announcement/components/publish-dialog", () => ({ PublishDialog: () => null }));
vi.mock("@/features/announcement/components/end-dialogs", () => ({ ExpireDialog: () => null, ArchiveDialog: () => null }));
vi.mock("@/features/announcement/use.announcement-form", () => ({
  usePublishSlot: () => ({}),
  useScheduleSlot: () => ({}),
  useExpireSlot: () => ({}),
  useArchiveSlot: () => ({}),
  useActionAnnouncement: () => ({
    deleteVersion: { mutateAsync: mocks.deleteVersion, isPending: false },
    createCorrection: { mutateAsync: mocks.createCorrection, isPending: false },
    cancelSchedule: { mutateAsync: mocks.cancelSchedule, isPending: false },
  }),
}));

import { AnnouncementDetail } from "@/features/announcement/components/announcement-detail";

const versionOf = (status: AnnouncementVersionStatus, overrides: Partial<ResponseAnnouncementVersionDTO> = {}) =>
  ({
    id: `ver-${status}`,
    number: 2,
    status,
    title: "Libur Akhir Tahun",
    body: "Kantor tutup.",
    ack_required: true,
    due_date: "2027-03-15",
    display_ends_at: null,
    publish_at: null,
    published_at: "2026-12-20T03:00:00.000Z",
    recipient_count: 340,
    ack_count: 300,
    pending_count: 40,
    ...overrides,
  }) as ResponseAnnouncementVersionDTO; // reason: only the fields that the page reads

const detailOf = (current: ResponseAnnouncementVersionDTO, overrides: Partial<ResponseAnnouncementDTO> = {}) =>
  ({
    id: "an-1",
    audience: {
      audience_mode: "filters",
      all_companies: false,
      companies: [{ id: "co-1", code: "MJ", name: "PT Maju" }],
      employee_types: [],
      divisions: [],
      positions: [],
      locations: [],
      employees: [],
    },
    recipients_fixed_at: "2026-12-20T03:00:00.000Z",
    current_version: current,
    open_version: null,
    versions: [
      { id: "ver-1", number: 1, status: "SUPERSEDED", published_at: "2026-12-01T03:00:00.000Z", ended_at: null, updated_at: "2026-12-01T03:00:00.000Z" },
      { id: current.id, number: current.number, status: current.status, published_at: current.published_at, ended_at: null, updated_at: "2026-12-20T03:00:00.000Z" },
    ],
    ...overrides,
  }) as ResponseAnnouncementDTO; // reason: only the fields that the page reads

const RECIPIENT = {
  employee_id: "11111111-1111-4111-8111-111111111111",
  employee_number: "E-001",
  full_name: "Budi Santoso",
  employee_status: "ACTIVE",
  acknowledged_at: null,
  overdue: true,
} as ResponseAnnouncementRecipientDTO;

const MANAGE_AND_PUBLISH = [PERMISSIONS.announcement.read, PERMISSIONS.announcement.manage, PERMISSIONS.announcement.publish];

function renderDetail(permissions: string[] = MANAGE_AND_PUBLISH) {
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
      <JotaiProvider store={store}>
        <AnnouncementDetail id="an-1" />
      </JotaiProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  mocks.detail = detailOf(versionOf("PUBLISHED"));
  mocks.other = undefined;
  mocks.state = { version: undefined, ack_status: undefined, ack_page: 1, ack_take: 25 };
  mocks.recipientData = { items: [RECIPIENT], total: 1 };
  for (const fn of [mocks.navigate, mocks.deleteVersion, mocks.createCorrection, mocks.cancelSchedule, mocks.setVersion, mocks.setAckStatus, mocks.setAckPage, mocks.recipients]) {
    fn.mockReset();
  }
  mocks.createCorrection.mockResolvedValue({ number: 3 });
  mocks.cancelSchedule.mockResolvedValue({});
});
afterEach(cleanup);

const has = (name: string) => screen.queryByRole("button", { name }) !== null || screen.queryByRole("link", { name }) !== null;

describe("header actions by status (DS-B01)", () => {
  it("a DRAFT shows Terbitkan and Ubah, and no correction or end action (AC1)", () => {
    mocks.detail = detailOf(versionOf("DRAFT", { published_at: null, ack_count: null, pending_count: null }));
    renderDetail();
    expect(has("Terbitkan")).toBe(true);
    expect(has("Ubah")).toBe(true);
    expect(has("Buat Koreksi")).toBe(false);
    expect(has("Akhiri Sekarang")).toBe(false);
  });

  it("a PUBLISHED version shows Buat Koreksi and Akhiri Sekarang, and no edit action (AC1)", () => {
    renderDetail();
    expect(has("Buat Koreksi")).toBe(true);
    expect(has("Akhiri Sekarang")).toBe(true);
    expect(has("Ubah")).toBe(false);
    expect(has("Terbitkan")).toBe(false);
  });

  it("an EXPIRED version shows Arsipkan only", () => {
    mocks.detail = detailOf(versionOf("EXPIRED"));
    renderDetail();
    expect(has("Arsipkan")).toBe(true);
    expect(has("Buat Koreksi")).toBe(false);
  });

  it("a SCHEDULED version shows Batalkan Jadwal and calls its endpoint (AC19)", async () => {
    mocks.detail = detailOf(versionOf("SCHEDULED", { published_at: null, publish_at: "2027-01-05T03:00:00.000Z" }));
    renderDetail();
    fireEvent.click(screen.getByRole("button", { name: "Batalkan Jadwal" }));
    await waitFor(() => expect(mocks.cancelSchedule).toHaveBeenCalledWith({ id: "an-1", number: 2 }));
  });

  it.each(["SUPERSEDED", "ARCHIVED"] as const)("a %s version shows no action", (status) => {
    mocks.detail = detailOf(versionOf(status));
    renderDetail();
    // The table toolbar has its own buttons ("Kolom"); the header actions are the seven named ones.
    for (const action of ["Terbitkan", "Ubah", "Hapus Draf", "Buat Koreksi", "Akhiri Sekarang", "Arsipkan", "Batalkan Jadwal"]) {
      expect(has(action), action).toBe(false);
    }
  });

  it("shows each action only with its key (FS01)", () => {
    renderDetail([PERMISSIONS.announcement.read]);
    expect(has("Buat Koreksi")).toBe(false);
    expect(has("Akhiri Sekarang")).toBe(false);
    cleanup();

    renderDetail([PERMISSIONS.announcement.read, PERMISSIONS.announcement.manage]);
    expect(has("Buat Koreksi")).toBe(true);
    expect(has("Akhiri Sekarang")).toBe(false);
  });
});

describe("corrections (AC5)", () => {
  it("Buat Koreksi creates the draft and opens its edit page", async () => {
    renderDetail();
    fireEvent.click(screen.getByRole("button", { name: "Buat Koreksi" }));
    await waitFor(() => expect(mocks.createCorrection).toHaveBeenCalledWith("an-1"));
    await waitFor(() =>
      expect(mocks.navigate).toHaveBeenCalledWith({ to: "/announcement/$id/edit", params: { id: "an-1" }, search: { version: 3 } }),
    );
  });

  it("an open correction shows the notice, a row in the history, and no second Buat Koreksi", () => {
    const draft = versionOf("DRAFT", { number: 3, published_at: null });
    mocks.detail = detailOf(versionOf("PUBLISHED"), {
      open_version: draft,
      versions: [
        { id: "ver-1", number: 1, status: "SUPERSEDED", published_at: null, ended_at: null, updated_at: "2026-12-01T03:00:00.000Z" },
        { id: "ver-PUBLISHED", number: 2, status: "PUBLISHED", published_at: "2026-12-20T03:00:00.000Z", ended_at: null, updated_at: "2026-12-20T03:00:00.000Z" },
        { id: draft.id, number: 3, status: "DRAFT", published_at: null, ended_at: null, updated_at: "2026-12-22T03:00:00.000Z" },
      ],
    });
    renderDetail();
    expect(screen.getByRole("status").textContent).toContain("Koreksi versi 3 masih berupa draf");
    const history = screen.getByRole("heading", { name: "Riwayat Versi" }).closest("section") as HTMLElement;
    expect(within(history).getByRole("button", { name: "v3" })).toBeTruthy();
    expect(has("Buat Koreksi")).toBe(false);
  });

  it("selecting a version in the history writes it to the URL state", () => {
    renderDetail();
    fireEvent.click(screen.getByRole("button", { name: "v1" }));
    expect(mocks.setVersion).toHaveBeenCalledWith(1);
  });
});

describe("audience, counts, and recipients (AC9, AC36)", () => {
  it("shows the audience and the acknowledgement counts", () => {
    renderDetail();
    expect(screen.getByText("PT Maju")).toBeTruthy();
    expect(screen.getByText(/340 penerima/)).toBeTruthy();
    expect(screen.getByText(/300 dari 340 sudah konfirmasi/)).toBeTruthy();
  });

  it("hides Konfirmasi and the recipient table when the version needs no acknowledgement", () => {
    mocks.detail = detailOf(versionOf("PUBLISHED", { ack_required: false, due_date: null, ack_count: null, pending_count: null }));
    renderDetail();
    expect(screen.queryByRole("heading", { name: "Konfirmasi" })).toBeNull();
    expect(mocks.recipients).not.toHaveBeenCalled();
  });

  it("lists the recipients with the overdue badge and writes the filter to the URL state", () => {
    renderDetail();
    expect(screen.getByText("Budi Santoso")).toBeTruthy();
    expect(screen.getByText("Terlambat")).toBeTruthy();
    expect(mocks.recipients).toHaveBeenCalledWith("an-1", 2, expect.objectContaining({ ack_page: 1 }));

    fireEvent.click(screen.getByRole("button", { name: "Belum konfirmasi" }));
    expect(mocks.setAckStatus).toHaveBeenCalledWith("pending");
  });

  it("shows the empty text of the pending filter", () => {
    mocks.state = { ...mocks.state, ack_status: "pending" };
    mocks.recipientData = { items: [], total: 0 };
    renderDetail();
    expect(screen.getByText("Tidak ada penerima yang belum konfirmasi.")).toBeTruthy();
  });

  it("shows another version from its own read", () => {
    mocks.state = { ...mocks.state, version: 1 };
    mocks.other = versionOf("SUPERSEDED", { number: 1, title: "Libur Lama", ack_count: 10, recipient_count: 20, pending_count: 10 });
    renderDetail();
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Libur Lama");
    expect(screen.getByText(/10 dari 20 sudah konfirmasi/)).toBeTruthy();
  });
});

describe("body rendering (AC45, AC53, FS03)", () => {
  it("renders raw HTML as text and never as an element", () => {
    mocks.detail = detailOf(versionOf("PUBLISHED", { body: "<script>alert(1)</script>" }));
    const { container } = renderDetail();
    expect(screen.getByText("<script>alert(1)</script>")).toBeTruthy();
    expect(container.querySelector("script")).toBeNull();
  });

  it("renders bold, bullets, and an https link through the renderer", () => {
    mocks.detail = detailOf(
      versionOf("PUBLISHED", { body: "**Penting**\n\n- satu\n- dua\n\n[Info](https://example.test/info)" }),
    );
    const { container } = renderDetail();
    expect(screen.getByText("Penting").tagName).toBe("STRONG");
    expect(container.querySelectorAll("li").length).toBeGreaterThanOrEqual(2);
    const link = screen.getByRole("link", { name: "Info" });
    expect(link.getAttribute("href")).toBe("https://example.test/info");
    expect(link.getAttribute("rel")).toContain("noopener");
  });
});
