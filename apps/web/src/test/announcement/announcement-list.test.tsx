/** @vitest-environment jsdom */
// T28: the HR list `/announcement` (announcement/ui.md; AC12, AC36). The real component, columns, and `DataTable`;
// fakes only for the data hooks, the router link, and the page title.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { currentUserAtom } from "@/features/auth/auth.store";
import type { ResponseAnnouncementAudienceSummaryDTO, ResponseAnnouncementListItemDTO } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";

const mocks = vi.hoisted(() => ({
  table: {
    queryParams: { page: 1, take: 25 } as Record<string, unknown>,
    page: 1,
    take: 25,
    setPage: vi.fn(),
    setStatus: vi.fn(),
    setCompany: vi.fn(),
    setSort: vi.fn(),
  },
  query: {
    items: [] as unknown[],
    total: 0,
    isLoading: false,
    isFetching: false,
    isError: false,
    refetch: vi.fn(),
  },
  useAnnouncementQuery: vi.fn(),
}));

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({ to, params, children }: { to: string; params?: { id?: string }; children: ReactNode }) =>
    createElement("a", { href: params?.id ? to.replace("$id", params.id) : to }, children),
}));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/announcement/use.announcement", () => ({
  ANNOUNCEMENT_LIST_TAKE: 25,
  useAnnouncementTableState: () => mocks.table,
  useAnnouncementQuery: (params: unknown) => {
    mocks.useAnnouncementQuery(params);
    return mocks.query;
  },
}));
vi.mock("@/features/settings/lookup/use.lookup", () => ({
  useLookupCompanies: () => ({ data: { pages: [{ items: [{ id: "co-1", name: "PT Maju", code: "MJ" }] }] }, isLoading: false }),
}));

import { AnnouncementList } from "@/features/announcement/components/announcement-list";

const AUDIENCE: ResponseAnnouncementAudienceSummaryDTO = {
  audience_mode: "filters",
  all_companies: false,
  companies: [
    { id: "co-1", code: "MJ", name: "PT Maju" },
    { id: "co-2", code: "SJ", name: "PT Sejahtera" },
  ],
  employee_type_count: 1,
  division_count: 0,
  position_count: 0,
  location_count: 0,
  employee_count: 0,
};

const ROW = {
  id: "an-1",
  title: "Libur Akhir Tahun",
  version_number: 2,
  status: "PUBLISHED",
  audience: AUDIENCE,
  recipient_count: 340,
  ack_count: 300,
  published_at: "2026-12-20T03:00:00.000Z",
  created_by_name: "Sari",
  updated_at: "2026-12-20T03:00:00.000Z",
} as ResponseAnnouncementListItemDTO;

function renderList(permissions: string[] = [PERMISSIONS.announcement.read, PERMISSIONS.announcement.manage]) {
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
        <AnnouncementList />
      </JotaiProvider>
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

beforeEach(() => {
  Object.assign(mocks.table, { page: 1, take: 25, queryParams: { page: 1, take: 25 } });
  Object.assign(mocks.query, { items: [ROW], total: 1, isLoading: false, isFetching: false, isError: false });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("announcement list rows (AC36, AC12)", () => {
  it("has one h1 and shows title, version, status label, audience, counts, and the publish time", () => {
    renderList();
    expect(screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent)).toEqual(["Pengumuman"]);
    const row = screen.getByRole("row", { name: /Libur Akhir Tahun/ });
    expect(within(row).getByRole("link", { name: "Libur Akhir Tahun" }).getAttribute("href")).toBe("/announcement/an-1");
    expect(within(row).getByText("v2")).toBeTruthy();
    expect(within(row).getByText("Diterbitkan")).toBeTruthy();
    expect(within(row).getByText(/PT Maju, PT Sejahtera/)).toBeTruthy();
    expect(within(row).getByText("300 / 340")).toBeTruthy();
    expect(within(row).getByText(formatWib("2026-12-20T03:00:00.000Z"))).toBeTruthy();
  });

  it("shows a dash in Konfirmasi for a version without the flag (A5) and in Diterbitkan for a DRAFT", () => {
    Object.assign(mocks.query, {
      items: [{ ...ROW, id: "an-2", title: "Draf", status: "DRAFT", ack_count: null, published_at: null, version_number: 1 }],
    });
    renderList();
    const row = screen.getByRole("row", { name: /Draf/ });
    expect(within(row).getByText("Draf", { selector: "span" })).toBeTruthy();
    expect(within(row).getAllByText("—")).toHaveLength(2);
  });

  it("summarizes an all-company audience and a list of employees", () => {
    Object.assign(mocks.query, {
      items: [
        { ...ROW, id: "an-3", title: "Semua", audience: { ...AUDIENCE, all_companies: true, companies: [] } },
        { ...ROW, id: "an-4", title: "Orang", audience: { ...AUDIENCE, audience_mode: "employees", companies: [], employee_count: 12 } },
      ],
    });
    renderList();
    expect(within(screen.getByRole("row", { name: /Semua/ })).getByText(/Semua Perusahaan/)).toBeTruthy();
    expect(within(screen.getByRole("row", { name: /Orang/ })).getByText("12 karyawan tertentu")).toBeTruthy();
  });

  it("shows exactly what the API sends: an out-of-scope announcement is not in the data (AC12)", () => {
    Object.assign(mocks.query, { items: [ROW], total: 1 });
    renderList();
    expect(screen.getAllByRole("row")).toHaveLength(2); // header and one row
    expect(screen.queryByText("Rahasia Perusahaan Lain")).toBeNull();
  });
});

describe("announcement list states (FU04)", () => {
  it("shows the skeleton while loading, with no row data and no empty text", () => {
    Object.assign(mocks.query, { items: [], isLoading: true });
    renderList();
    expect(screen.queryByText("Libur Akhir Tahun")).toBeNull();
    expect(screen.queryByText("Belum ada pengumuman.")).toBeNull();
  });

  it("shows the empty state with the create action for a manager", () => {
    Object.assign(mocks.query, { items: [], total: 0 });
    renderList();
    expect(screen.getByText("Belum ada pengumuman.")).toBeTruthy();
    expect(screen.getAllByRole("link", { name: /Buat Pengumuman/ })).toHaveLength(2);
  });

  it("shows the filtered-empty text and no create action in the body", () => {
    Object.assign(mocks.table, { queryParams: { page: 1, take: 25, status: "ARCHIVED" } });
    Object.assign(mocks.query, { items: [], total: 0 });
    renderList();
    expect(screen.getByText("Tidak ada pengumuman yang cocok. Ubah filter.")).toBeTruthy();
    expect(screen.getAllByRole("link", { name: /Buat Pengumuman/ })).toHaveLength(1);
  });

  it("shows the load error with a retry that calls refetch", () => {
    Object.assign(mocks.query, { items: [], isError: true });
    renderList();
    fireEvent.click(screen.getByRole("button", { name: "Coba Lagi" }));
    expect(mocks.query.refetch).toHaveBeenCalledTimes(1);
  });
});

describe("+ Buat Pengumuman needs announcement:manage", () => {
  it("shows for a manager and links to /announcement/new", () => {
    renderList();
    expect(screen.getByRole("link", { name: /Buat Pengumuman/ }).getAttribute("href")).toBe("/announcement/new");
  });

  it("is hidden for a reader, also in the empty state", () => {
    Object.assign(mocks.query, { items: [], total: 0 });
    renderList([PERMISSIONS.announcement.read]);
    expect(screen.queryByRole("link", { name: /Buat Pengumuman/ })).toBeNull();
    expect(screen.getByText("Belum ada pengumuman.")).toBeTruthy();
  });
});

describe("filters and paging go to the URL and the API (FU06)", () => {
  it("passes the URL params to the query hook and does not sort or filter the rows itself", () => {
    Object.assign(mocks.table, { queryParams: { page: 3, take: 25, status: "PUBLISHED", company_id: "co-1" } });
    renderList();
    expect(mocks.useAnnouncementQuery).toHaveBeenCalledWith({ page: 3, take: 25, status: "PUBLISHED", company_id: "co-1" });
  });

  it("the status filter writes the URL state", () => {
    renderList();
    fireEvent.click(screen.getByRole("combobox", { name: "Status" }));
    fireEvent.click(screen.getByText("Diterbitkan", { selector: "[cmdk-item], [role=option], [role=option] *" }));
    expect(mocks.table.setStatus).toHaveBeenCalledWith("PUBLISHED");
  });

  it("the company filter writes the URL state", () => {
    renderList();
    fireEvent.click(screen.getByRole("combobox", { name: "Perusahaan" }));
    fireEvent.click(screen.getByText("PT Maju", { selector: "[cmdk-item], [role=option], [role=option] *" }));
    expect(mocks.table.setCompany).toHaveBeenCalledWith("co-1");
  });

  it("offers only the five listed statuses, never SUPERSEDED", () => {
    renderList();
    fireEvent.click(screen.getByRole("combobox", { name: "Status" }));
    const labels = [...document.querySelectorAll("[cmdk-item], [role=option]")].map((o) => o.textContent);
    expect(labels).toEqual(["Draf", "Terjadwal", "Diterbitkan", "Berakhir", "Diarsipkan"]);
  });
});
